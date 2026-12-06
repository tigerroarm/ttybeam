# 自托管

TTYBeam 由两部分组成：

- **relay**：Cloudflare Worker + Durable Object，负责房间、presence、TTL 和密文/控制消息转发；
- **viewer**：纯静态站点，在浏览器中解密终端字节并显示 xterm.js 终端。

CLI 在用户自己的 macOS/Linux/WSL 主机上运行。当前仓库只提供 Cloudflare Workers relay；
要换成别的 server runtime，需要实现同一份 [PROTOCOL.md](../PROTOCOL.md) v1 数据面。

自托管适合需要自己的域名、日志策略、网络入口或 Cloudflare 账号的团队。它不会自动解决
中国大陆可达性、合规接入或 SLA 问题，部署后仍需在目标网络实测。

## 1. 需要准备

- 一个 Cloudflare 账号；
- Node.js `>=22.12` 和 npm；
- 可选的 WSS 自定义域名；域名所在 Zone 必须接入同一个 Cloudflare 账号；
- relay 的 Wrangler 项目、viewer 的静态托管项目；
- 如果要让 viewer 走 HTTPS，relay 必须使用 `wss://`，不能混用 `ws://`。

当前设计适合低流量和体验用途。生产使用前请阅读免费的 Cloudflare 配额、Durable Objects
计费规则和自己的安全要求。

## 2. 部署 relay

```sh
git clone https://github.com/tigerroarm/ttybeam.git
cd ttybeam/relay
npm ci
npm run check
npx wrangler login
npm run deploy
```

`npm run check` 会做 TypeScript 检查、relay 测试和 `wrangler deploy --dry-run`。
`npm run deploy` 执行 `wrangler deploy`。

部署完成后先检查健康接口：

```sh
curl -fsS https://ttybeam-relay.<account-subdomain>.workers.dev/healthz
```

预期返回类似：

```json
{"ok":true,"service":"ttybeam-relay","version":"0.1.0","protocol":1}
```

如果健康检查失败，先查看 `npm run deploy` 的输出和 Cloudflare 控制台，不要继续配置 viewer。

## 3. 绑定 relay 自定义域名

仓库默认只启用 `workers_dev: true`，不绑定任何维护者专属域名，因此可以直接部署到自己的
Cloudflare 账号。若要把 relay 放到已接入同一账号的自定义域名，再增加自己的 `routes` 条目。

下面是一个自定义域示例。`workers_dev: false` 是可选项，用于关闭公共 `workers.dev` 入口：

```jsonc
"workers_dev": false,
"routes": [
  { "pattern": "relay.example.com", "custom_domain": true }
]
```

保存后重新部署：

```sh
cd relay
npm run check
npm run deploy
```

然后验证：

```sh
curl -fsS https://relay.example.com/healthz
```

自定义域名改变的是入口，不改变协议、Durable Object 或客户端认证规则。若域名还配置了严格
的 TLS、代理或访问策略，请确认 WebSocket upgrade 能通过。

## 4. 配置并部署 viewer

### 指向自己的 relay

viewer 优先读取页面里的 `window.TTYBEAM_RELAY`。编辑 `site/public/config.js`：

```js
window.TTYBEAM_RELAY = "wss://relay.example.com/ws";
```

HTTPS viewer 必须连接 `wss://`。本地的 `ws://127.0.0.1:...` 只用于本地开发。

如果希望用构建环境变量提供 fallback，可以把 `config.js` 中的值留空，再设置
`VITE_RELAY_URL`：

```sh
VITE_RELAY_URL=wss://relay.example.com/ws npm run build
```

但页面中的 `window.TTYBEAM_RELAY` 优先级更高，已有硬编码值时空环境变量不会覆盖它。

如果自托管 fork 要替换站点文案中的默认域名，也应更新 `site/site-config.ts` 的 `domain`
和 `githubRepo`。这些内容主要影响页面链接和展示，不负责连接 relay。

### 构建

```sh
cd site
npm ci
npm run check
npm run build
```

产物在 `site/dist`。仓库里的 `site/public/_redirects` 和 `site/public/404.html` 会处理
`/t/<room>` 这类 viewer 路由；部署整个 `dist`，不要只上传首页 HTML。

### 部署到 Cloudflare Pages

可以在 Cloudflare Pages 控制台新建项目，指向仓库的 `site` 目录：

- 构建命令：`npm ci && npm run build`
- 输出目录：`dist`

也可以在本地构建后用 Wrangler 上传：

```sh
npx wrangler pages project create ttybeam-viewer
npx wrangler pages deploy dist --project-name ttybeam-viewer
```

项目名和自定义域名按自己的环境替换。建议 viewer 使用根路径 `/t/<room>` 部署；当前资源路径
和 viewer 路由按根路径设计，未经适配不要直接放到任意子路径。

在 Pages 中绑定 `viewer.example.com` 之类的自定义域名。最终要让：

- `https://viewer.example.com` 能正常加载 viewer；
- viewer 的 `config.js` 指向 `wss://relay.example.com/ws`；
- 两个域名都能从目标网络访问，WebSocket upgrade 成功。

## 5. 让 CLI 使用自托管入口

```sh
export TTYBEAM_RELAY="wss://relay.example.com/ws"
export TTYBEAM_VIEWER="https://viewer.example.com"

ttybeam share
```

只临时切换 relay 时：

```sh
ttybeam share --relay wss://relay.example.com/ws
```

当前没有 `--viewer` 参数，viewer 基址只能用 `TTYBEAM_VIEWER`。如果只改了其中一端：

- CLI 仍会生成公共 viewer 的链接，但 viewer 指向你自托管的 relay；
- 或 viewer 地址正确，但它内部的 relay 配置仍指向公共 relay。

两种都会造成连接或认证失败。部署后用 `ttybeam share` 生成一条链接，在浏览器中完整走通
只读和可写两条路径。

## 5.1 通过 Tailscale 访问私有 relay

Tailscale 提供的是网络接入。TTYBeam 目前没有 `--tailscale` 开关，也不能把 Tailscale 的
身份自动映射成 TTYBeam 的用户。下面的方式适合内部测试：relay 只暴露在 tailnet 内，host
和打开 viewer 的设备都在同一个 tailnet。

在一台 tailnet 机器上启动本地 relay：

```sh
cd relay
npm ci
npm run dev -- --local --port 8787
```

另开一个终端，把这个端口发布到 tailnet：

```sh
tailscale serve --bg 8787
tailscale serve status
```

`tailscale serve` 会给出类似下面的地址，并自动使用 Tailscale 的证书：

```text
https://relay-host.tailnet-name.ts.net
```

先验证健康接口：

```sh
curl -fsS https://relay-host.tailnet-name.ts.net/healthz
```

把 viewer 的 `site/public/config.js` 指向同一个地址：

```js
window.TTYBEAM_RELAY = "wss://relay-host.tailnet-name.ts.net/ws";
```

host 也用这个地址生成链接：

```sh
TTYBEAM_RELAY=wss://relay-host.tailnet-name.ts.net/ws \
TTYBEAM_VIEWER=https://viewer.example.com \
ttybeam share
```

viewer 站点可以是自己的 Cloudflare Pages 部署，也可以是局域网或 tailnet 里的静态站点。
打开链接的设备必须能访问这个 relay 地址，否则页面能加载，WebSocket 仍会连接失败。

这里的 `wrangler dev` 是开发服务器，适合验证路径和内部临时使用。生产环境要自己维护运行
relay 的机器、监控、升级和 TLS，并确认 Tailscale ACL 只允许需要访问的人。Tailscale
不会自动解决中国大陆可达性、Cloudflare 账号限制或 TTYBeam 的 shell 权限边界。

## 6. 本地开发

### 终端 A：启动 relay

```sh
cd relay
npm install
npm run dev -- --local --port 8787
```

本地 WebSocket 地址通常是：

```text
ws://127.0.0.1:8787/ws
```

健康检查：

```sh
curl -fsS http://127.0.0.1:8787/healthz
```

### 终端 B：启动 viewer

先把 `site/public/config.js` 指向本地 relay：

```js
window.TTYBEAM_RELAY = "ws://127.0.0.1:8787/ws";
```

然后：

```sh
cd site
npm install
npm run dev
```

Vite 默认端口通常是 5173；若端口被占用，以实际输出为准。

### 终端 C：启动 host

```sh
TTYBEAM_RELAY=ws://127.0.0.1:8787/ws \
TTYBEAM_VIEWER=http://127.0.0.1:5173 \
go run ./cmd/ttybeam share
```

本地配置不要提交到公开仓库，尤其是带真实 relay 地址或团队域名的定制配置。

## 7. 配置项一览

| 位置 | 名称 | 作用 |
| --- | --- | --- |
| host CLI | `TTYBEAM_RELAY` | relay WebSocket 基址；默认指向公共 `workers.dev` 入口 |
| host CLI | `TTYBEAM_VIEWER` | 生成分享链接使用的 viewer 站点基址 |
| host CLI | `--relay <url>` | 覆盖 `TTYBEAM_RELAY` |
| host CLI | `--ttl <时长>` | 会话 TTL，默认 30 分钟，最大 2 小时 |
| host CLI | `--name <名称>` | relay presence 中显示的名称 |
| viewer | `window.TTYBEAM_RELAY` | 页面运行时连接的 relay，优先级最高 |
| viewer 构建 | `VITE_RELAY_URL` | 当 `window.TTYBEAM_RELAY` 为空时的构建期 fallback |
| relay | `relay/wrangler.jsonc` | Worker 名、DO binding、SQLite、路由和 observability |
| installer | `TTYBEAM_VERSION` | 固定要下载的 Release 版本 |
| installer | `TTYBEAM_INSTALL_DIR` | 安装目录，默认 `~/.local/bin` |

## 8. 免费额度和容量

Cloudflare 的额度会调整，部署前请以官方页面为准：

- <https://developers.cloudflare.com/workers/platform/limits/>
- <https://developers.cloudflare.com/durable-objects/platform/limits/>

当前实现按 Workers Free / Durable Objects Free 的低流量场景设计。免费计划常见的量级是
每天约 100,000 个请求；WebSocket 建连、入站消息和 TTL alarm 可能计入请求或 DO 用量，
具体统计和限制随 Cloudflare 产品规则变化。免费账号的 Durable Objects 使用 SQLite-backed
存储；仓库中的 `Room` 正是 SQLite-backed DO。

每个 room 对应一个 Durable Object。房间只保留 auth hash、TTL 和每个连接的少量 attachment；
host 断开或房间过期后删除。WebSocket Hibernation 可减少空闲连接时持续运行的计费时长，
但连接建立、消息和 alarm 仍会消耗额度。

公共免费 relay 不适合承诺 SLA、高并发长期会话或受监管的数据。需要稳定运营时，使用自己的
账号、监控、告警和合适的 Cloudflare 计划，并为其他入口故障准备回退方案。

## 9. 自托管安全提醒

- relay 不需要服务端会话 secret；不要在环境变量或代码里伪造一个“relay 解密密钥”。
- 应用层会保存 room 的 auth hash，直到房间关闭或到期。它不是终端内容密钥，但仍是敏感准入材料。
- 终端内容不应出现在 URL query、日志、trace 或错误上报里。relay 明确拒绝 `k`/`i` 额外参数。
- `wrangler.jsonc` 默认开启 observability 采样。平台 trace 可能包含请求 URL 等元数据；请检查
  Cloudflare 的日志、sampling 和保留策略，按自己的合规要求调整。
- 使用可信的 viewer 构建。浏览器必须读取 URL fragment 中的密钥，页面脚本一旦被篡改，就无法
  保证密钥不外泄。
- 给 viewer 和 relay 配置有效 TLS；生产环境不要使用 `ws://` 或自签证书糊弄用户。
- 公共 relay 没有内置用户账号体系。room auth、8 viewer 上限和 TTL 是协议限制，不是完整的
  abuse 防控；面向公网时可在平台层评估限流、监控和告警。
- 自托管不改变 shell 权限边界。协作链接依然等于把当前 shell 权限交给对方。

更多威胁模型见 [security.md](security.md)，relay 内部细节和错误码见
[relay/README.md](../relay/README.md)。

## 10. 中国大陆网络

`workers.dev` 在中国大陆不保证可达：可能遇到 DNS/TLS 干扰、运营商或企业策略拦截、跨境
延迟和丢包。绑定自定义域名或把 relay 部署到自己的 Cloudflare 账号，只是减少对公共
`workers.dev` 域名的依赖，仍然需要实测。

注意事项：

- 在目标城市、移动网络、公司网络和常用运营商下测试 HTTPS 与 WSS；
- 检查企业代理和 TLS 检查是否会中断 WebSocket；
- Cloudflare 的“中国大陆网络”需要单独的企业方案与合规接入，不能由普通免费域名替代；
- 对大陆有明确 SLA 要求时，需要评估位于合适区域的自托管 relay、独立域名、证书和监控；
- 当前仓库没有第二套 server runtime，替换 Cloudflare 时必须实现 `PROTOCOL.md` 兼容的数据面。

不要为了绕过公司或运营商策略而隐藏流量；是否允许这样做属于组织合规和网络政策问题。

## 11. 已知运维边界

- 一个房间只有一个 host，最多 8 个 viewer；
- 默认 TTL 30 分钟，最大 2 小时；
- host 断开后房间关闭，viewer 不能靠重连恢复已结束的会话；
- relay 不排队、不持久化、不保证每个 viewer 收到每一帧；
- viewer 不发送 resize，host 的 PTY 尺寸是唯一真相；
- TUI 重连只依赖 host 的原始 PTY ring buffer，不保证完整内部状态；
- 没有内置账号、角色、审计报表或按 viewer 撤销能力；
- 公共入口和自托管入口都没有 SLA。

## 12. 升级

升级时先拉取代码，再分别更新 relay 和 viewer，最后运行一次端到端检查：

```sh
git pull

cd relay
npm ci
npm run check
npm run deploy

cd ../site
npm ci
npm run check
npm run build
```

保留上一版 viewer 的 Pages 部署或静态产物，以便在浏览器兼容性或配置问题时回滚。若协议版本
发生变化，不要只升级一端；先阅读 `PROTOCOL.md` 和 release notes。
