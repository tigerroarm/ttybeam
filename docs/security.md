# 安全说明

TTYBeam 会把一个真实终端会话送到浏览器。只读链接能看到终端输出，协作链接还可能向该
shell 输入。请把分享链接当成凭据，把协作链接当成当前 shell 的访问权限，而不是一条普通网址。

> TTYBeam 当前处于 `0.x` 阶段。仓库没有声明通过第三方安全审计，也没有可用性或安全 SLA。
> “端到端加密”只描述协议中的终端数据帧，不等于匿名、绝对安全或对终端内容的脱敏。

漏洞报告方式见文末。一般安全策略和受影响版本说明见仓库根目录的 [SECURITY.md](../SECURITY.md)。

## 1. 组件与信任边界

| 组件 | 会接触什么 | 不应该接触什么 |
| --- | --- | --- |
| host 上的 CLI/PTY | 明文终端输入输出、`out_secret`、可写会话的 `in_secret` | 不要求用户提供云端账号 |
| 浏览器的 viewer 页面 | URL fragment 中的密钥、解密后的终端内容、可写会话输入 | 不把 fragment 作为 HTTP 请求发给站点 |
| viewer 静态站点 | 页面资源、请求路径中的 room ID、访问者网络元数据 | 不应获得 `#` 后的密钥；前提是部署的页面代码可信 |
| relay | room、auth hash、presence、TTL、连接方向、帧大小/数量、密文 | 不应持有 `out_secret` / `in_secret`，不应解密终端内容 |
| Cloudflare 平台 | 网络连接、请求/trace 等平台元数据，具体取决于配置和产品策略 | 应用代码不要求它保存终端明文 |
| 链接接收者 | 完整链接，以及自己浏览器/设备上的解密内容 | 只读链接不包含输入密钥；可写链接包含输入能力 |

host 通过出站 WebSocket 连接 relay，不需要开放入站端口。viewer 也直接连接 relay。relay
负责房间和消息转发，不是操作系统沙箱。

## 2. 密钥与帧流转

每个会话在 host 本地生成随机材料：

```text
room_id   = base64url(random 12 bytes)
out_secret = base64url(random 32 bytes)
in_secret  = base64url(random 32 bytes)   # 仅 --writable
auth       = hex(SHA-256(UTF-8(out_secret)))
```

注意：`auth` 和 HKDF 使用的是 `out_secret` 的**base64url 文本字节**，不是先解码后的 32 字节。
Go host 和浏览器 viewer 必须保持同一口径。

```text
output_key = HKDF-SHA256(
  ikm  = out_secret,
  salt = room_id,
  info = "ttybeam/v1/output"
)

input_key = HKDF-SHA256(
  ikm  = in_secret,
  salt = room_id,
  info = "ttybeam/v1/input"
)
```

终端帧使用 AES-256-GCM。relay 只解析帧类型和必要的明文路由头，不解析 nonce、密文或
终端明文：

```text
0x01 host -> all viewers:
     type | seq:u64 | nonce:12 | ciphertext + tag:16

0x02 viewer -> host:
     type | viewer_id:22 | seq:u64 | nonce:12 | ciphertext + tag:16

0x03 host -> one viewer:
     type | target_viewer_id:22 | seq:u64 | nonce:12 | ciphertext + tag:16
```

Associated data 绑定协议版本、room ID、方向、接收方身份和单调序号：

```text
ttybeam/v1/<room_id>/output/<seq>
ttybeam/v1/<room_id>/direct/<target_viewer_id>/<seq>
ttybeam/v1/<room_id>/input/<viewer_id>/<seq>
```

server 只用十进制 ASCII 将序号放进 AAD，避免 Go、浏览器和 relay 对编码方式产生分歧。
host 按 viewer 记录最后接受的输入序号，拒绝重复、倒退、未知或已离开身份的输入；viewer
则拒绝当前连接上已经接受过的旧输出序号，浏览器自动重连还会保留已接受的高水位。新 viewer
必须先收到绑定当前随机身份的定向 `meta` 锚帧，之后才处理广播；快照也使用定向帧，已有
viewer 不会被清屏或重复接收整段回放。relay 不能伪造该锚帧、重放已接受序号，也不能改投
定向帧。

因此，同一段密文不能简单地换到另一个房间、另一个方向或另一个 viewer 身份使用。relay
不参与密钥派生，也不解析终端明文。

## 3. URL fragment 能保护什么

分享链接形如：

```text
https://viewer.example.com/t/<room_id>#k=<out_secret>
https://viewer.example.com/t/<room_id>#k=<out_secret>&i=<in_secret>
```

- `#` 后的内容由浏览器片段处理，不会作为 HTTP 请求路径或查询参数发送给 viewer 站点。
- host 不把 secret 放进 relay 的 query string；relay 明确拒绝 `k`、`i` 等额外 query 参数。
- viewer 会在本地用 fragment 计算 auth 和密钥，随后立即用 `history.replaceState` 把 fragment
  从当前地址栏移除；密钥只保留在页面内存和闭包中，刷新页面需要重新打开原链接。
- fragment **不是**“只有我能看到”的保险箱。页面 JavaScript 必须读取它，所以恶意或被篡改的
  viewer 代码、浏览器扩展、调试工具、录屏、剪贴板、聊天记录和浏览器历史仍可能拿到完整链接。
- 完整链接是 bearer credential。拿到只读链接的人可以看，拿到可写链接的人可以输入；协议没有
  按用户身份区分的访问控制，也不能只撤销某一个人的权限。要撤销，结束整个会话。
- relay 在应用层只看到 room ID、auth hash 和连接信息。viewer 静态站点通常在请求路径里看到
  room ID，但不会收到 fragment。

不要把真实分享链接粘贴到公开 issue、公开聊天、CI 日志或截图里。

## 4. 只读与可写

权限在 host 本地执行，不由 relay 判断：

- 只读链接只含 `out_secret`，可以派生输出密钥，不能派生输入密钥。
- 可写会话额外生成 `in_secret`，协作链接同时包含两类材料。
- 只读 host 的 codec 没有输入密钥，收到 `0x02` 输入帧也无法解密，会直接丢弃。
- relay 不知道某条 viewer 链接是只读还是可写，只按方向转发密文。

这不是“分享观看权限”而已。可写链接允许对端向当前 PTY 输入，效果等同于让对端操作你的
shell。对端能执行什么，取决于该 shell 的用户权限、环境、挂载和本机策略：

- 可以读取该用户可读的文件和环境变量；
- 可能修改文件、运行命令、访问网络或凭据；
- 如果本机允许无密码的 `sudo` 或其他提权，风险也会随之扩大；
- TTYBeam 没有命令白名单、逐命令确认、会话内角色或审计后台。

只读也不等于适合展示秘密。输出可能包含 token、密码、私有源码、日志和数据库内容；viewer
看到的就是 host 程序实际打印出来的字节。

## 5. relay 和平台元数据

relay 应用层需要处理以下信息：

- room ID；
- 主机名和 viewer 显示名；
- host/viewer 角色；
- auth hash；
- TTL、连接/断开时间、连接数；
- 数据帧方向、数量或大小等传输事实；
- 协议错误码和 presence 事件。

这些控制消息和元数据没有经过终端数据的端到端加密。Cloudflare 还可能按平台策略处理 IP、
边缘节点、请求/trace 和网络元数据；仓库中的 Worker 配置默认开启 observability 采样。
自托管时应按自己的合规要求检查日志保留和平台设置。

**relay 不知道终端明文，不等于看不到你在使用它。** TTYBeam 不提供匿名性，也不隐藏双方的
网络位置。

## 6. 分享前 scrollback 与回放

TTYBeam 启动的是一个新的 PTY：

- 不会读取已有 shell、已有进程或桌面的旧 scrollback；
- 分享开始后，host 在内存里保留最近最多 2 MiB 的原始 PTY 输出；
- viewer 新加入或重连时，会收到当前 `meta` 和这些原始字节的分片回放；
- host 到 relay 使用有界异步发送队列；上行持续拥塞时会结束会话保护本地 PTY，而不是阻塞 shell；
- 因此，**分享开始之后、viewer 加入之前**打印的内容，也可能通过 snapshot 被后来者看到；
- viewer 的 xterm.js 本地保留最多 5000 行可视回滚，但它不是 relay 的持久存储，也不代表能
  取回 ring buffer 之外的 host 历史。

如果分享前已经在一个旧 shell 里打印了 secret，TTYBeam 不会把它带进新会话，但它也无法清理
旧 shell、旧终端或系统日志里的内容。分享前应在正确的会话里操作，并避免把敏感输出写进
会生成快照的管道。

TUI、全屏应用和 alternate screen 的回放只承诺“发送原始 PTY 字节”，不承诺恢复应用私有状态、
丢失的按键、未重绘区域或内部模型。需要可靠状态时，请重开会话或应用。

## 7. 主要威胁模型

| 对手/风险 | 协议提供的保护 | 残余风险 |
| --- | --- | --- |
| 被动网络观察者 | WSS/TLS 保护传输；终端帧另有 AES-256-GCM；输出与输入密钥分离 | 仍能看到连接时间、流量大小和网络位置等元数据；TLS 终止和证书信任仍属于浏览器/系统边界 |
| 恶意或失陷的 relay | 没有 secret，无法正常派生输出/输入密钥，不能解密终端内容；不能凭空伪造有效 GCM 密文；每次连接以绑定当前 viewer 身份的定向 meta 锚帧开始；输入/输出序号与 viewer 身份绑定，已接受的重复或倒退帧会被拒绝 | 可以观察元数据、拒绝服务、丢弃或延迟帧；可以伪造 relay 自己产生的 presence/error 控制消息；不能注入旧终端帧、改投定向帧或重放已接受序号 |
| 拿到只读链接的人 | 没有输入密钥，正常路径不能输入 | 可以看到并转发所有终端输出；链接可以在有效期内被继续传播，直到 8 个 viewer 名额用尽 |
| 拿到协作链接的人 | 输入需要 `in_secret` 派生密钥 | 等同于当前 shell 权限；没有逐命令审批、沙箱或用户级撤销 |
| viewer 页面已失陷或静态站被篡改 | 正常协议下站点服务器拿不到 fragment | 页面 JS 在浏览器内能读取 fragment 和明文；供应链、XSS 或恶意扩展可绕过这套边界 |
| host 或 viewer 设备被入侵 | 没有额外保护 | 终端、明文、密钥都在端点内存中；端点失守超出 TTYBeam 的防护范围 |
| 恶意终端内容/逃逸序列 | viewer 是 xterm.js；OSC 52 剪贴板写入被显式拦截 | TTYBeam 不会对任意 ANSI/OSC 输出做内容消毒，也不保证所有终端 escape 行为安全；只应连接可信 shell |
| 未授权扫描/暴力尝试 | room ID 有 96 位随机量，secret 有 256 位随机量；relay 比较 auth | relay 不提供用户账号、应用层速率限制或匿名网络防护；仍可能被 DoS，房间存在时 auth 错误也会产生可观察事件 |

### 不在防护范围内

- 防住已经控制 host 的人；
- 防住已经控制 viewer 浏览器或手机的人；
- 防止终端程序主动打印 secret；
- 防止协作方滥用其 shell 权限；
- 提供匿名网络、隐藏 IP 或抵抗流量分析；
- 提供持久审计、合规留存或多租户账号体系；
- 保证公共 relay 的可用性、延迟、审查风险或地区可达性。

## 8. 操作建议

- 默认只发只读链接；确认对方身份和任务后才生成 `--writable`。
- 使用满足需要的短 TTL；默认 30 分钟已经足够许多排障场景。
- 把完整链接当作密码对待，使用可信渠道传递，不写进工单、截图或公开日志。
- 分享前确认目标 shell、工作目录和身份；不要在不信任的会话里直接输入 secret。
- 意识到“分享开始后”的输出可能被迟到或重连的 viewer 看到。
- 完成工作后按本地 `Ctrl-]` 或退出 shell。需要立刻收回权限时，结束整个会话；现有实现
  不支持单独踢出某一个 viewer。
- 如果终端内容已经泄露，停止会话并按凭据本身的流程轮换 token/密码；不要只依赖关闭标签页。
- 自托管时使用可信 viewer 构建、正确的 TLS/WSS 配置和自己的域名，并检查日志与 observability
  设置。relay 不保存终端内容，不代表平台 trace 不包含 room ID 或网络元数据。

## 9. 报告漏洞

请不要在公开 issue 中披露可利用细节、真实分享链接、secret 或生产终端输出。

首选 GitHub 私密漏洞报告：

<https://github.com/tigerroarm/ttybeam/security/advisories/new>

若该入口暂不可用，请通过仓库维护者公开资料中的联系方式联系，并提供：

- 受影响版本或 commit；
- 最小复现步骤；
- 影响范围；
- 已脱敏的日志或截图。

项目处于 `0.x` 阶段，只为最新 release 和 `main` 分支提供安全修复，不提供长期支持承诺。
