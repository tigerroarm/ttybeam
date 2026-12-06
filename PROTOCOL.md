# TTYBeam Wire Protocol v1

TTYBeam 刻意只做一层很窄的协议：relay 负责房间、连接身份和消息转发；终端内容
在 host 与 viewer 之间做端到端加密。relay 只解析帧类型和路由头，不接触 ANSI、
PTY 或命令明文。本文档描述 v0.1.0 发布前最终的 v1 wire contract。

## 1. 会话材料

host 本地生成：

```text
room_id     = base64url(random 12 bytes)
out_secret  = base64url(random 32 bytes)
in_secret   = base64url(random 32 bytes)  // 仅协作链接包含
auth        = hex(sha256(UTF-8(out_secret)))
```

`out_secret` 是链接里的 base64url 文本；做哈希和 HKDF 时直接使用这段文本的
UTF-8 字节，不先做 base64url 解码。host、viewer 和 relay 测试都必须使用同一
约定。

链接：

```text
只读: https://<viewer>/t/<room_id>#k=<out_secret>
协作: https://<viewer>/t/<room_id>#k=<out_secret>&i=<in_secret>
```

`#` fragment 不会发送给网站服务器。viewer 读取 `#k` / `#i` 后立即用
`history.replaceState` 移除 fragment，密钥只保留在页面内存和闭包中。刷新页面
需要重新打开 host 给出的原链接。

## 2. Relay WebSocket

连接：

```text
wss://<relay>/ws?room=<room_id>
```

连接后 5 秒内发送 JSON hello：

```json
{
  "v": 1,
  "t": "hello",
  "role": "host",
  "auth": "<hex sha256(out_secret)>",
  "ttl": 1800,
  "name": "difan 的 MacBook"
}
```

viewer：

```json
{
  "v": 1,
  "t": "hello",
  "role": "viewer",
  "auth": "<hex sha256(out_secret)>",
  "name": "手机浏览器"
}
```

每次成功的 viewer 连接由 relay 分配一个不可预测的身份：

```text
viewer_id = base64url(random 16 bytes)  // 精确 22 个 ASCII 字符
```

字符集为 `[A-Za-z0-9_-]`，不允许空值、截断、填充或超长值。viewer_id 是连接
身份，不是权限凭证；它不能由 viewer 在 hello 中自行选择。

relay 控制消息：

```json
{"v":1,"t":"ready","role":"host","room":"..."}
{"v":1,"t":"ready","role":"viewer","room":"...","viewer_id":"<22 chars>"}
{"v":1,"t":"peer","event":"join","name":"...","viewer_id":"<22 chars>"}
{"v":1,"t":"peer","event":"leave","name":"...","viewer_id":"<22 chars>"}
{"v":1,"t":"error","code":"room_full","message":"..."}
```

host 的 `ready` 不含 `viewer_id`；host 从 viewer 的 `peer join` 学习其身份，
从 `peer leave` 移除该身份。规则：

- 第一个成功 hello 的 host 创建房间。
- room 不存在、auth 不匹配、重复 host、超过 8 个 viewer：拒绝。
- host 断开后房间立即关闭。
- 默认 TTL 30 分钟，最大 2 小时。
- Cloudflare Durable Object 每个房间一个实例。
- 成功 hello 后，relay 的第一条服务端消息必须是 `ready`；在 `ready` 之前
  viewer 不得发送或处理二进制帧。
- 每条 viewer WebSocket 连接只接受一次有效 `ready`；重复 `ready` 必须忽略，
  不能重置 viewer 的输入序号或输出高水位。
- relay 在向 host 转发该 viewer 的任何二进制帧之前，必须在 host 的同一
  WebSocket 上先写入对应的 `peer join`，保证 host 读到 join 后才读输入。

## 3. 二进制帧

hello 之后只发送二进制 WebSocket 帧。整数均为 8 字节无符号大端。所有明文头
都计入 relay 的 128 KiB 单帧上限：

```text
byte 0: frame_type

0x01  host -> all viewers
      type | seq:u64 | nonce:12 | ciphertext + tag:16

0x02  viewer -> host
      type | viewer_id:22 ASCII | seq:u64 | nonce:12 | ciphertext + tag:16

0x03  host -> one viewer
      type | target_viewer_id:22 ASCII | seq:u64 | nonce:12 | ciphertext + tag:16
```

语义：

- `0x01` 是实时广播输出，relay 发给所有当前 viewer。
- `0x03` 是定向输出，relay 只发给 target viewer；未知或已离开的合法 target
  可以安全丢弃，非法 target 头属于协议错误。
- `0x02` 的 `viewer_id` 必须与 relay 当前连接分配的身份一致；relay 只校验
  这个明文路由头，不解析密文。
- 完整二进制帧（含 `0x03` 的 target 头）最大 128 KiB，等于上限允许通过，
  超过即拒绝。

### 3.1 密钥

```text
output_key = HKDF-SHA256(
  ikm  = out_secret,
  salt = room_id,
  info = "ttybeam/v1/output",
  len  = 32
)

input_key = HKDF-SHA256(
  ikm  = in_secret,
  salt = room_id,
  info = "ttybeam/v1/input",
  len  = 32
)
```

### 3.2 AAD 与序号

序号 `<seq>` 在 AAD 中一律使用无符号十进制 ASCII（无前导零），不是二进制：

```text
broadcast output:
"ttybeam/v1/" + room_id + "/output/" + <seq>

directed output:
"ttybeam/v1/" + room_id + "/direct/" + target_viewer_id + "/" + <seq>

viewer input:
"ttybeam/v1/" + room_id + "/input/" + viewer_id + "/" + <seq>
```

- host 的广播和定向输出共享一个只增不减的全局 `output_seq`；不同 viewer
  之间允许出现空洞。
- viewer 每个 WebSocket 连接从输入 `seq=0` 开始，之后每条输入帧独立递增。
- host 为每个已 join 的 viewer_id 记录最后已认证的输入 seq。重复、倒退、
  未知、已离开或异常 viewer_id 的输入帧直接丢弃；viewer 重新连接会获得新
  viewer_id 并从 0 开始。
- host 在本次 host 会话内保留已离开 viewer_id 的 tombstone。延迟重放的
  `peer join` 不能复活旧序号状态。
- viewer 在每次连接上必须先收到一条定向给当前随机 `viewer_id` 的 `meta` 帧，
  才能处理广播输出；AAD 使用当前 `viewer_id`，恶意 relay 无法把旧 broadcaster
  帧或给其他 viewer 的定向帧改造成这枚锚帧。锚帧之后只接受严格更大的 seq。
  浏览器自动重连还会保留已接受的高水位。
- JSON snapshot 分片内部的 `seq` 是回放分片序号，与外层帧的全局
  `output_seq` 是两套独立的序号。

### 3.3 明文 JSON

密文内是 UTF-8 JSON：

```json
{"t":"meta","cols":120,"rows":36,"title":"~/code","ttl":1800,"writable":true}
{"t":"snapshot","seq":0,"last":false,"d":"<base64 raw pty replay chunk>"}
{"t":"term","d":"<base64 pty bytes>"}
{"t":"exit","code":0}
{"t":"input","d":"<base64 bytes>"}
{"t":"ping","ts":1760000000000}
```

viewer 不发送 resize。host 的本地 PTY 尺寸是唯一真相，避免远端把本地终端挤
变形。移动端只缩小本地显示，不改变 host PTY 的 cols/rows。

## 4. 只读与协作

relay 不知道 viewer 是只读还是可写。权限由 host 本地判断：

- 只读链接只有 `out_secret`，无法派生 `input_key`。
- 协作链接同时包含 `in_secret`。
- host 用 `input_key` 解密 viewer 帧；解密失败的 `0x02` 帧直接丢弃。
- 可写链接等同于把当前 shell 权限交给对方，UI 必须明确警告。

## 5. 定向回放与顺序

host 在内存中保留最近最多 2 MiB 的原始 PTY 输出。新 viewer 加入或 viewer
重连时：

1. host 只向该 viewer 发送 `meta`（`0x03`）；
2. host 只向该 viewer 发送若干 `snapshot` 分片（`0x03`）；
3. 实时输出继续以 `0x01` 广播。

host 用同一把发送锁串行化“定向 meta + snapshot”和实时广播；relay 对同一目标
连接按 WebSocket 写入顺序转发。因此新 viewer 先收到完整定向回放，再收到之后
产生的实时帧。其他已连接 viewer 不接收这次回放，也不会被清屏。

原始字节回放能让 xterm.js 恢复大部分屏幕状态，但不承诺恢复任意 TUI 的完整
内部状态。每片原始数据最多 24 KiB，确保 base64 + JSON 后仍低于 relay 单帧
上限。`seq=0` 表示一次新的回放；`last=true` 结束回放。空回放为
`{"t":"snapshot","seq":0,"last":true,"d":""}`。

## 6. 输入分片

浏览器把大段粘贴和 IME 文本按 UTF-8 码点边界切成每片原始字节不超过
64 KiB 的多条 `0x02` 输入帧，按原顺序串行发送。不得拆开多字节 UTF-8 字符。
每个分片单独加密、单独递增 viewer 输入 seq；只有输入帧采用这一分片策略。

## 7. 安全边界与剩余风险

- relay 只能看到房间 ID、viewer_id、连接时间、流量大小、序号和密文。
- relay 不能读取或伪造通过 AES-GCM 认证的终端内容；篡改 id、target、seq 或
  ciphertext 会导致 host 或 viewer 拒绝该帧。
- 不把 `out_secret` / `in_secret` 放在 query string，避免进入访问日志。
- 浏览器读取 fragment 后立即清除地址栏中的密钥；这不等于可靠的密钥 zeroize，
  JavaScript 无法保证内存即时擦除。
- 默认只读；可写链接必须由 host 主动发给对方。
- 禁止 viewer 的 OSC 52 写剪贴板。
- 不默认回放分享之前的 scrollback；ring buffer 从分享开始时才算。
- host 本地按 `Ctrl-]`、关闭 shell 或 TTL 到期即结束；`Ctrl-C` 正常转发给子 PTY。
- 输出全局 seq 能阻止 viewer 当前连接重放已接受的旧帧。每次连接必须以绑定当前
  `viewer_id` 的定向 `meta` 锚帧开始，恶意 relay 不能在该连接注入更旧的广播帧。
  浏览器自动重连保留已接受的输出高水位。relay 仍不能伪造、重放已接受 seq，也不能
  把定向帧改发给其他 viewer。
- relay 仍可拒绝服务、丢弃、延迟或重排不同 WebSocket 的到达，也可伪造控制
  消息。协议在身份或 AAD 不匹配时 fail closed，但不能提供可用性保证。

## 8. 成熟方案映射

- 房间 / 链接配对：参考 tmate、upterm、sshx。
- 浏览器终端：xterm.js + PTY-over-WebSocket。
- relay 抽象：参考 Wave Terminal 的窄数据面，而不是暴露整个控制面。
- 权限分层：只读链接 / 协作链接，避免一上来就交出 shell。

TTYBeam 不试图替代 SSH、tmux 或远程桌面。它解决的是“我现在就想让另一个人看/接管
这个终端，但不想共享整块屏幕”的高频场景。
