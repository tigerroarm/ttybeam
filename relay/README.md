# TTYBeam Relay

TTYBeam 的 relay。一个房间承载一个加密的终端工作区，工作区里可以有多个终端会话；
relay 只管理房间、presence 和消息转发，不解析会话 ID、终端内容，也不持有
`out_secret` / `in_secret`。

> 终端工作区，换台设备就能打开。

## 实现

- Cloudflare Workers + Durable Objects + TypeScript。
- 每个 `room_id` 映射到一个 SQLite-backed Durable Object；本仓库的 `Room`
  class 使用 WebSocket Hibernation API，空闲时不会持续计费运行时长。
- `GET /healthz`：返回服务版本与协议版本。
- `GET /ws?room=<room_id>`：WebSocket upgrade。
- 本地可使用 `ws://` 或 `wss://`；部署后由浏览器当前页面的协议选择
  `ws://` / `wss://`，HTTPS 页面必须使用 `wss://`。

健康检查示例：

```json
{"ok":true,"service":"ttybeam-relay","version":"0.3.0","protocol":1}
```

当前公共入口（免费体验，无 SLA）：

```text
wss://ttybeam-relay.difanmu.workers.dev/ws
wss://relay.difan.dpdns.org/ws                 # 可选自定义域入口
```

本 checkout 不包含托管账号凭据。公共入口可能因额度、网络或部署状态变化而不可用；
问题时请以目标账号的实际 deploy 输出和健康检查为准：

```sh
curl -fsS https://ttybeam-relay.difanmu.workers.dev/healthz
```

## 协议边界

严格使用 `PROTOCOL.zh-CN.md` 的 wire protocol。成功 hello 后，该连接收到的第一条
服务端消息一定是：

```json
{"v":1,"t":"ready","role":"host","room":"..."}
{"v":1,"t":"ready","role":"viewer","room":"...","viewer_id":"<22 chars>"}
```

`ready` 之后，客户端可能收到 `peer` JSON，也可能直接收到二进制密文；二者
先后顺序不作保证。hello 后 relay 只转发三类二进制帧：

- `0x01`：host -> 所有 viewer，广播某个会话的实时输出。
- `0x02`：viewer -> host；relay 校验明文 `viewer_id` 必须等于当前连接。
- `0x03`：host -> 指定 `viewer_id` 的 viewer，用于工作区信息、会话元数据和定向回放；
  relay 只读取并校验 target 头，不解析密文。

relay 不解析帧内 nonce、密文、AES-GCM tag、序号语义或明文 JSON。viewer 加入时，
relay 分配 16 字节随机 `viewer_id`，并在转发该 viewer 的输入帧之前，先向 host
写入对应的 `peer/join`。

新 viewer 的第一条 host 密文应由 host 用 `0x03` 定向发送 `workspace` 帧，随后再发送
每个会话的 `meta` 和 snapshot。relay 看不到这些 JSON 类型，只按 target 转发；因此
工作区枚举、会话切换和只读/可写权限都在 host/viewer 的应用层处理。

### auth 口径

CLI 侧按冻结口径计算：

```text
auth = hex(SHA-256(UTF-8(out_secret 的 base64url 文本)))
```

relay **不自行解码、不重算 hash**。host 首次成功 hello 提供的 64 位 hex
成为房间基准；viewer hello 只提交同样的 hex，relay 做常量时间比较。host 与
viewer 的 auth 不一致时返回 `auth_failed`。`out_secret` / `in_secret` 不进入
URL query，也不会被 relay 记录。

### 房间规则

- room id 必须是 16 位 base64url（12 字节随机数的 base64url 文本）。
- query 只允许一个 `room`；出现 `k`、`i` 或其他额外参数直接拒绝。
- host 必须先创建房间；一个房间同时只有一个 host。
- viewer 最多 8 个；第 9 个返回 `room_full`。
- 一个工作区最多 24 个终端；这是 host 本地限制，relay 不解析或统计会话。
- 连接后 5 秒内必须发送 JSON hello，否则返回 `hello_timeout` 并关闭。
- `name` 可选，最长 128 个字符；缺省时显示为“主机”或“访客”。
- TTL 不带时默认 1800 秒；小于 1 或非整数拒绝；大于 7200 秒按 7200 秒
  截断。TTL 从 host hello 起算，不因流量续期。
- host 的关闭事件到达后立即删除房间状态并关闭所有 viewer。
- 单条二进制 WebSocket 消息（包含首字节）最大 131072 字节；超出返回
  `frame_too_large`。
- 二进制消息为空或首字节与发送方向不符时返回 `invalid_frame`。
- 房间到期返回 `room_expired`；host 断开发送 `room_closed` 后关闭连接。

viewer 加入时，relay 先向新 viewer 发送 `ready`，然后发送已有 peer 的
`peer/join`，并向 host 和已有 viewer 广播新 peer 的 `peer/join`。viewer 退出
时向其余连接广播 `peer/leave`。客户端仍不应依赖 presence 与密文的相对顺序。

### 错误码

HTTP：

| code | 状态 | 含义 |
| --- | --- | --- |
| `invalid_room` | 400 | room 缺失、重复或格式错误 |
| `invalid_query` | 400 | 出现 `room` 之外的 query 参数 |
| `upgrade_required` | 426 | `/ws` 没有 WebSocket upgrade |
| `not_found` | 404 | 路径不存在 |
| `method_not_allowed` | 405 | 非 GET |
| `relay_unavailable` | 500 | Durable Object 暂时不可用 |

WebSocket `{"v":1,"t":"error","code":"...","message":"..."}`：

`invalid_hello`、`unsupported_version`、`invalid_ttl`、`hello_required`、
`hello_timeout`、`room_not_found`、`auth_failed`、`host_exists`、
`room_full`、`binary_required`、`invalid_frame`、`frame_too_large`、
`room_closed`、`room_expired`。

关闭码使用标准语义：`1001` 房间关闭/过期，`1003` hello 后发送文本，
`1008` 协议或鉴权错误，`1009` 帧过大，`1011` socket error。客户端应以 JSON
错误码为准，`message` 文案可能调整。

## 本地开发与测试

要求 Node.js >= 22.12。

```sh
cd relay
npm install
npm run typecheck
npm test
npx wrangler deploy --dry-run
```

`npm test` 会启动真实本地 Wrangler runtime（测试端口 `8797`），用 Node
WebSocket 客户端覆盖健康检查、hello/auth、ready 首消息、viewer_id 分配、
定向帧路由、身份不匹配、8 viewer 上限、host 断开、TTL、5 秒超时和 128 KiB
边界。

手动启动：

```sh
npm run dev -- --local --port 8787
# 或：npx wrangler dev --local --local-protocol https --port 8787
```

本地 URL 为 `ws://127.0.0.1:8787/ws?room=<room_id>`；HTTPS 本地开发为
`wss://127.0.0.1:8787/ws?room=<room_id>`，需接受 Wrangler 的本地自签证书。

## 部署

仓库内无需设置任何 server-side secret；relay 不保存会话密钥。使用已登录的
Cloudflare 账号：

```sh
cd relay
npm ci
npm run deploy
```

只需要重跑 dry-run 验证配置时：

```sh
npx wrangler deploy --dry-run
```

`wrangler.jsonc` 已配置：

- Worker 名：`ttybeam-relay`
- Durable Object binding：`ROOMS` -> `Room`
- SQLite-backed DO class 声明：`exports.Room`
- `workers_dev: true`

部署后可访问 `https://ttybeam-relay.<account-subdomain>.workers.dev/healthz`。

### 自定义域名

把域名所在 Zone 接入同一个 Cloudflare 账号，然后在 `wrangler.jsonc` 中取消
`routes` 注释并替换主机名：

```jsonc
"routes": [
  { "pattern": "relay.example.com", "custom_domain": true }
]
```

自定义域名只改变可达入口，不改变协议、Durable Object 或客户端 auth 规则。

### 自托管

这个 Worker 可以复制到自己的 Cloudflare 账号部署，再绑定自己的域名；不需要
使用公共 `workers.dev` 域名。完全脱离 Cloudflare 的自托管需要实现同一
`PROTOCOL.zh-CN.md` 数据面，客户端通过 relay base URL 切换；本仓库不提供第二种
server runtime。

### 免费额度与扩容

当前实现按 Workers Free / Durable Objects Free 设计：

- Workers Free 每天 100,000 请求；单次 Worker HTTP 请求 CPU 默认 10 ms。
- Durable Objects Free 每天 100,000 请求；WebSocket 建连、入站消息和 alarm
  会消耗 DO 请求额度，出站 WebSocket 消息本身不按一条请求计费。
- Free 账号只支持 SQLite-backed Durable Objects。
- 每个 DO 只保存房间 auth hash、TTL 和每个连接的少量 attachment；房间关闭或
  过期后删除。
- Hibernation API 使空闲连接休眠，避免按整个连接时长计费；但每个房间 TTL
  alarm 与零散消息仍会消耗请求。

额度可能随 Cloudflare 政策调整，部署前以
<https://developers.cloudflare.com/workers/platform/limits/> 和
<https://developers.cloudflare.com/durable-objects/platform/limits/> 为准。
公共免费 relay 适合体验和低流量使用，不适合承诺 SLA 或高并发长期会话。

## 中国大陆网络

`workers.dev` 在中国大陆并不可靠，可能被 DNS/TLS 干扰、被企业或运营商网络
拦截，也可能只是跨境延迟和丢包严重。它只适合作为免费公共入口，不应作为
大陆可用性的默认保证。

可选的工程策略：

- 绑定自定义域名；仍需实测当地运营商、移动网络和公司代理下的 WSS 连通性。
- 把同一 Worker 部署到自己的 Cloudflare 账号和自有域名，减少对公共
  `workers.dev` 的依赖。
- 对大陆有明确 SLA 要求时，使用位于合适区域的自托管 relay，并配置可信 TLS
  证书、独立域名和监控。协议本身不依赖 Cloudflare。
- Cloudflare 的“中国大陆网络”需要单独的企业方案与合规接入，并不等同于
  普通自定义域名。
- WebSocket 穿透失败时，浏览器终端会断线；host 应保留重连/结束整个工作区的逻辑。

relay 只转发端到端加密密文，但这不意味着可以忽略入口安全：房间 ID、连接
时间和流量元数据对 relay 可见，auth hash 是可进入房间的 bearer 材料，不能
写进日志、query、错误或不必要的监控标签。

## 已知限制

- 一个 host 掉线后，依赖平台交付 WebSocket close/error 事件；异常网络分区下
  只能尽快而非物理瞬时关闭房间。
- relay 不排队、不回放、不保证慢速客户端一定收到每一帧；PTY snapshot 与重连
  由 host 负责。
- relay 不理解工作区、会话 ID、只读/可写权限或 resize；这些仍在密文内或由 host
  本地处理。当前浏览器 viewer 不发送任意远端 resize。
- 入站消息到达 relay 后才能检查 128 KiB 上限，平台自身更大的 WebSocket
  消息仍会先由运行时接收。
- 房间 auth hash 存在 DO storage 中直到房间关闭/过期；不持久化任何终端内容。
