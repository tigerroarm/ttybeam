# TTYBeam 线路协议 v1

[English](PROTOCOL.md) | 简体中文

TTYBeam 刻意只做一层很窄的协议：一个 relay 房间承载一个终端工作区，工作区可以包含
多个终端会话。relay 负责房间、连接身份和消息转发；工作区里的终端内容在 host 与
viewer 之间做端到端加密。relay 只解析帧类型和路由头，不接触会话 ID、ANSI、PTY 或
命令明文。本文档描述 v0.3.0 的 v1 线路协议。

## 1. 工作区材料

每次分享时，host 为整个工作区本地生成一组材料：

```text
room_id     = base64url(random 12 bytes)
out_secret  = base64url(random 32 bytes)
in_secret   = base64url(random 32 bytes)  // 可写分享生成；--read-only 不生成
auth        = hex(sha256(UTF-8(out_secret)))
```

`ttybeam` 和 `ttybeam share` 默认启动可写工作区；`--read-only` 启动只看权限的
工作区。`out_secret` 是链接里的 base64url 文本；做哈希和 HKDF 时直接使用这段文本
的 UTF-8 字节，不先做 base64url 解码。host、viewer 和 relay 测试都必须使用同一约定。

链接：

```text
只读: https://<viewer>/t/<room_id>#k=<out_secret>
可写: https://<viewer>/t/<room_id>#k=<out_secret>&i=<in_secret>
```

`#` fragment 不会发送给网站服务器。普通浏览器 viewer 读取 `#k` / `#i` 后立即用
`history.replaceState` 移除 fragment，密钥只保留在页面内存和闭包中；刷新页面需要
重新打开 host 给出的原链接。`wave join` 创建的 Wave 内嵌页面会保留完整链接，因为
Wave 会把当前 URL 写回本地面板配置。一条可写链接打开整个工作区；多个会话不是多个
房间，也不需要为每个会话单独分享。

## 2. 中继 WebSocket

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
- 一个房间只承载一个工作区；工作区最多 24 个终端会话。会话上限由 host 本地执行，
  relay 不解析会话 ID，也不单独统计会话数量。
- host 正常关闭时，房间立即结束。如果 host 连接异常断开，房间会保留 60 秒，同一 host 可以恢复。host 的 hello 带有恢复哈希，这个哈希不在任何分享链接里，拿到链接的人不能变成 host。这段时间内 viewer 保持连接，并会收到 host 暂时离开的通知。host 没有回来时，房间才关闭。重连 hello 会设置 `resume_only`，不能新建房间。
- 默认 TTL 30 分钟，最大 2 小时。
- hello 之后，host 可以发送 `{"v":1,"t":"extend","ttl":<秒>}`。relay 最多把房间延长到创建后的两小时，更新每条连接，并回复 `{"v":1,"t":"extended","ttl":<剩余秒数>}`。viewer 在 hello 之后仍然不能发送文本。
- Cloudflare Durable Object 每个房间一个实例。
- 成功 hello 后，relay 的第一条服务端消息必须是 `ready`；在 `ready` 之前
  viewer 不得发送或处理二进制帧。
- 每条 viewer WebSocket 连接只接受一次有效 `ready`；重复 `ready` 必须忽略，
  不能重置 viewer 的输入序号或输出高水位。
- relay 在向 host 转发该 viewer 的任何二进制帧之前，必须在 host 的同一
  WebSocket 上先写入对应的 `peer join`，保证 host 读到 join 后才读输入。
- viewer 加入后，host 的第一条密文必须是用 `0x03` 定向给该 viewer 的 `workspace`
  帧；在它之前，viewer 不得处理广播输出。该帧同时是本次连接的应用层锚点。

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

- `0x01` 是某个会话的实时广播输出，relay 发给所有当前 viewer；密文 JSON 里的
  `sid` 指向具体会话。
- `0x03` 是定向输出，用于 `workspace`、每个会话的 `meta` / snapshot 和后续单播
  状态；relay 只发给 target viewer。未知或已离开的合法 target 可以安全丢弃，
  非法 target 头属于协议错误。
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
- viewer 在每次连接上必须先收到一条定向给当前随机 `viewer_id` 的 `workspace`
  帧，才能处理广播输出；AAD 使用当前 `viewer_id`，恶意 relay 无法把旧 broadcaster
  帧或给其他 viewer 的定向帧改造成这枚锚帧。锚帧之后只接受严格更大的 seq。
  浏览器自动重连还会保留已接受的高水位。
- JSON snapshot 分片内部的 `seq` 是回放分片序号，与外层帧的全局
  `output_seq` 是两套独立的序号。
- 同一工作区的所有会话共享输出/输入密钥；帧内 JSON 的 `sid` 区分会话。序号是
  工作区连接层面的认证状态，不是每个会话各有一套输入/输出计数器。

### 3.3 明文 JSON

密文内是 UTF-8 JSON：

```json
{"t":"workspace","name":"host","writable":true,"ttl":1800,"sessions":[{"id":"<sid>","title":"~/code","cols":120,"rows":36,"closable":false,"kind":"pty"}]}
{"t":"session","event":"add","session":{"id":"<sid>","title":"Terminal 2","cols":120,"rows":36,"closable":true,"kind":"pty"}}
{"t":"session","event":"remove","session":{"id":"<sid>","title":"Terminal 2","cols":120,"rows":36,"closable":true,"kind":"pty"}}
{"t":"session","event":"error","message":"..."}
{"t":"session","event":"ended","message":"..."}
{"t":"meta","sid":"<sid>","cols":120,"rows":36,"title":"~/code","ttl":1800,"writable":true}
{"t":"snapshot","sid":"<sid>","seq":0,"last":false,"d":"<base64 raw pty replay chunk>"}
{"t":"term","sid":"<sid>","d":"<base64 pty bytes>"}
{"t":"exit","sid":"<sid>","code":0}
{"t":"input","sid":"<sid>","d":"<base64 bytes>"}
{"t":"control","action":"create","cols":120,"rows":36}
{"t":"control","action":"close","sid":"<sid>"}
```

- `workspace` 是 viewer 每次连接的锚帧，列出当前所有会话；`writable` 是工作区
  权限，不是单个会话权限。浏览器用本地标签页/面板切换会话，不需要额外的切换命令。
- `closable` 表示该会话能否由 viewer 单独关闭；Wave 分享中的原有 pane 为 `false`。
  `kind` 当前为 `pty` 或 `wave`，viewer 只把它当展示标记，不据此改变权限。
- `session/add`、`session/remove`、`session/error`、`session/ended` 广播工作区
  结构或状态变化；`session/ended` 表示整个工作区结束。
- `meta` 更新某个会话的尺寸和标题，`snapshot` 是该会话的回放分片，`term` 是实时
  PTY 字节，`exit` 表示单个会话退出。
- `input` 向 `sid` 对应的会话写入原始字节。可写 viewer 也可以发送 `control`。
  `create` 新建一个会话，`close` 关闭带 `closable=true` 的会话。host 管理的初始
  终端、Wave 原有 pane 或未知会话会拒绝 `close`，返回 `session/error`。

`sid` 是 host 生成的 11 字符 base64url 会话标识。浏览器 viewer 不发送 resize；
host 的 PTY 尺寸是唯一真相，移动端只缩小本地显示。当前协议没有远端 resize 控制，
未知控制动作会被 host 拒绝。

## 4. 只读与可写工作区

relay 不知道 viewer 是只读还是可写。权限由 host 本地判断：

- 只读链接只有 `out_secret`，无法派生 `input_key`。
- 可写链接同时包含 `in_secret`；`ttybeam` 和 `ttybeam share` 默认生成这种链接。
- host 用 `input_key` 解密 viewer 帧；解密失败的 `0x02` 帧直接丢弃。
- 只读 viewer 能收到所有会话的 `workspace`、`meta`、snapshot 和实时输出，也能在
  浏览器里切换标签页，但不能输入、创建或关闭会话。
- 可写 viewer 可以向任意 `sid` 输入，创建新会话，并关闭 `closable=true` 的会话；
  切换会话是 viewer 本地状态。
- 一个工作区最多 24 个终端会话和 8 个 viewer。TTYBeam 自己启动的初始终端和 Wave
  原有 pane 不能从远端单独关闭；host 结束分享时，整个工作区一起结束。
- 可写链接等同于把 host 用户在工作区所有会话里的权限交给对方，UI 必须明确警告。

## 5. 定向回放与顺序

每个会话在 host 内存中分别保留最近最多 2 MiB 的原始 PTY 输出。新 viewer 加入或
viewer 重连时：

1. host 只向该 viewer 发送 `workspace`（`0x03`），列出当前所有会话；
2. 对每个会话，host 只向该 viewer 发送一条 `meta`（`0x03`）；
3. 对每个会话，host 只向该 viewer 发送若干 `snapshot` 分片（`0x03`）；
4. 实时输出继续以 `0x01` 广播，密文中的 `sid` 决定写入哪个会话。

工作区列表决定标签页顺序，不要求各终端按同一顺序回放。发起端可以先发送历史较短的
终端。同一终端的元数据仍先于快照，且分片编号连续。

host 用同一把发送锁串行化“定向 workspace + meta + snapshot”和实时广播；relay
对同一目标连接按 WebSocket 写入顺序转发。因此新 viewer 先完成工作区和所有会话的
定向回放，再收到之后产生的实时帧。其他已连接 viewer 不接收这次回放，也不会被清屏。

原始字节回放能让 xterm.js 恢复大部分屏幕状态，但不承诺恢复任意 TUI 的完整
内部状态。每片原始数据最多 24 KiB，确保 base64 + JSON 后仍低于 relay 单帧
上限；viewer 最多接受 128 片。`seq=0` 表示一次新的回放；`last=true` 结束回放。
空回放为 `{"t":"snapshot","sid":"<sid>","seq":0,"last":true,"d":""}`。

## 6. 输入分片

浏览器把大段粘贴和 IME 文本按 UTF-8 码点边界切成每片原始字节不超过
64 KiB 的多条 `0x02` 输入帧，按原顺序串行发送。不得拆开多字节 UTF-8 字符。
每个分片单独加密、单独递增 viewer 输入 seq；只有输入帧采用这一分片策略。
`control` 的 create/close 请求是独立的加密 JSON，不需要按文本字符边界切分。
当前浏览器 viewer 不发送 resize 控制；host 的 PTY 尺寸仍由 host 管理和回传给 viewer。

## 7. 安全边界与剩余风险

- relay 只能看到房间 ID、viewer_id、连接时间、流量大小、序号和密文；它看不到
  工作区/会话 JSON、`sid` 或终端明文。
- relay 不能读取或伪造通过 AES-GCM 认证的终端内容；篡改 id、target、seq 或
  ciphertext 会导致 host 或 viewer 拒绝该帧。
- 不把 `out_secret` / `in_secret` 放在 query string，避免进入访问日志。
- 普通浏览器页面读取 fragment 后立即清除地址栏中的密钥。Wave 内嵌页面会保留完整
  链接，因为 Wave 需要把 URL 写回本地面板配置。这不能可靠擦除内存中的密钥；
  JavaScript 无法保证内存即时擦除。
- 分享默认可写；`--read-only` 不包含输入密钥，只开放观看。
- 禁止 viewer 的 OSC 52 写剪贴板。
- TTYBeam 自己创建的终端只回放本工作区创建后的 PTY 输出，每个终端会话的 ring buffer
  从该 PTY 创建时才算。接入适配器读取已有面板时会取当前终端快照，默认最多 512 KiB，
  快照可能包含分享开始前的内容。
- host 本地按 `Ctrl-]`、TTL 到期，或最后一个终端退出时，结束整个工作区。初始终端退出时，只有没有其他终端还开着，分享才结束。`Ctrl-C` 正常转发给当前 PTY。
- 输出全局 seq 能阻止 viewer 当前连接重放已接受的旧帧。每次连接必须以绑定当前
  `viewer_id` 的定向 `workspace` 锚帧开始，恶意 relay 不能在该连接注入更旧的广播帧。
  浏览器自动重连保留已接受的输出高水位。relay 仍不能伪造、重放已接受 seq，也不能
  把定向帧改发给其他 viewer。
- TTYBeam 自己启动 PTY 和 shell。tmux 适配器接入当前 tmux 窗口里的其他面板。Wave 适配器通过本地 RPC 接入当前 Wave 工作区已有的终端面板，也能在浏览器请求时创建真实 Wave 终端。没有提供本地接口时，TTYBeam 接不进 SSH 或其他应用里的既有终端。
- relay 仍可拒绝服务、丢弃、延迟或重排不同 WebSocket 的到达，也可伪造控制
  消息。协议在身份或 AAD 不匹配时 fail closed，但不能提供可用性保证。

## 8. 成熟方案映射

- 房间 / 链接配对：参考 tmate、upterm、sshx。
- 浏览器终端：xterm.js + PTY-over-WebSocket。
- relay 抽象：参考 Wave Terminal 的窄数据面，避免暴露整个控制面。
- 工作区复用：一个房间复用一条加密连接，承载多个带 `sid` 的终端会话。
- 权限分层：只读工作区 / 可写工作区，避免把输入和会话控制混在观看权限里。

TTYBeam 不试图替代 SSH、tmux 或远程桌面。主路径是新建一组终端。tmux 适配器可以接入当前 tmux 窗口里的其他面板。Wave 适配器也能把当前 Wave 工作区里已有的终端面板接到浏览器，并允许浏览器新建真实 Wave 终端。它解决的是“我现在就需要在另一台设备上继续使用这组终端，但不想共享整块屏幕”的场景。
