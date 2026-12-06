# 常见问题

## 它到底是什么？

### TTYBeam 和屏幕共享有什么区别？

TTYBeam 分享的是一个**新启动的终端 PTY**，传输的是终端字节，不是桌面视频。对方看不到你的
浏览器、通知、编辑器窗口或其他 GUI 内容。

它仍然会输出该终端能打印的一切，包括提示符、日志、MOTD、命令回显和敏感信息。不要因为它
不是屏幕共享就随意展示秘密。

### 能替代 SSH、tmux 或远程桌面吗？

不能：

- SSH 适合长期、受控的远程登录和自动化；
- tmux 适合让会话在断线后继续存活；
- 远程桌面适合必须看 GUI 的场景；
- TTYBeam 适合临时把一个新 PTY 分享给别人看或接管。

TTYBeam 不持久化 shell，不管理已有 tmux 会话，也不能挂接已有进程。

### 对方需要安装客户端吗？

viewer 不需要。对方使用支持 WebSocket 和 WebCrypto 的现代浏览器即可。host 需要安装
`ttybeam` CLI。

### 支持 Windows 吗？

原生 Windows 暂不支持。Windows 用户需要在 WSL 中运行 host CLI。viewer 可以是 Windows
浏览器。

### 能接管我已经开着的 shell、tmux pane 或进程吗？

不能。`ttybeam share` 会启动一个新的 `$SHELL`；`ttybeam share -- <命令>` 会启动一个新的
命令 PTY。它没有附着到现有文件描述符、进程或终端状态的能力。

TTYBeam 不读取旧 shell 的 scrollback，也不能让远端直接进入你当前的交互式 shell。

### 能直接接管 Wave Terminal 里已有的 terminal block 吗？

不能。当前不是 Wave 原生插件，也没有接入 Wave 的 terminal/PTY 生命周期。你可以在 Wave 的
block 里运行 `ttybeam`，但分享的是 TTYBeam 新开的 PTY，不是那个已有 block。

详见 [wave.md](wave.md)。

### 支持多个 host 或多人同时操作吗？

一个房间只有一个 host。viewer 最多 8 个，但可写会话中的输入会进入同一个 PTY，多人同时
输入会产生交错，TTYBeam 不做输入仲裁。

需要多个独立会话时，分别运行多个 `ttybeam share`，每个会话有自己的房间和链接。

## 权限与安全

### 默认只读吗？

是。`ttybeam share` 默认只生成输出链接。只读链接没有输入密钥，viewer 在正常协议下不能发送
可被 host 解密的输入。

### 加 `--writable` 后会发生什么？

TTYBeam 会额外生成 `in_secret` 和一条协作链接。打开这条链接的人可以向当前 shell 输入，
等同于把该 shell 的权限交给对方。

协作链接没有更细的命令白名单、审批弹窗或用户角色。不要发给不信任的人，也不要公开发布。

### 只读链接安全吗？

它降低了“对方误输入或主动操作”的风险，但没有降低“对方看到终端输出”的风险。token、密码、
私有日志和源码都会按 host 实际打印的内容显示出来。

只读也不限制对方截图、复制或转发链接。链接本身仍然是可以传播的 bearer credential。

### “端到端加密”是不是代表匿名、绝对安全？

不是。终端数据帧在 host 和 viewer 之间使用 AES-256-GCM，relay 正常路径下只能转发密文。
但：

- relay 仍能看到 room、时间、流量、auth hash 等元数据；
- 完整链接可以被转发，协议没有用户身份系统；
- 已失陷的 host、viewer 或浏览器扩展能看到明文和密钥；
- 终端程序主动打印的秘密不会被阻止；
- 当前没有公开的第三方审计结论，也没有 SLA。

所以应使用“终端内容对 relay 不可读”来描述协议保护，而不是“匿名”或“绝对安全”。

### relay 能看到终端内容吗？

正常实现中不能。relay 只处理房间、presence、认证哈希和密文帧，不解析 ANSI 或 PTY 内容。
它仍能看到连接和传输元数据。

恶意或被攻破的 relay 可以拒绝服务、丢帧或延迟，也可以伪造 presence/error 之类的控制消息；
它还可能在新 viewer 连接的首帧上尝试展示一条更旧的广播。输入和输出帧带认证序号，已接受的
重复或倒退帧会被拒绝；定向回放只发给目标 viewer。完整边界见 [PROTOCOL.md](../PROTOCOL.md)。
relay 不能在不知道密钥的情况下解密或伪造新的有效终端密文。

### 分享链接泄露了怎么办？

立刻结束会话（host 按本地 `Ctrl-]` 或退出 shell）。当前没有按单个 viewer 撤销的能力，也没有
把只读会话升级或降级为另一条链接的操作。

如果终端中已经输出过 token、密码或私有内容，应按对应系统流程轮换凭据，而不是只关闭标签页。

### 分享前的输出会被看到吗？

TTYBeam 不读取旧 shell 的 scrollback。但分享开始后会维护最近最多 2 MiB 的原始 PTY 输出，
新加入或重连的 viewer 会收到快照。因此，**分享开始之后、viewer 加入之前**打印的内容仍可能
被补发。

### 能复制终端文字吗？

可以手动选择文字并使用 viewer 的复制按钮，或使用浏览器/系统选择菜单。终端应用通过 OSC 52
写系统剪贴板的请求会被 viewer 拦截，并显示提示。

### 会不会阻止终端里的恶意内容？

不会做内容消毒。TTYBeam 传输原始终端字节，xterm.js 负责解释。OSC 52 被拦截只是其中一项
边界，不代表任意 escape sequence、终端程序输出或 shell 命令都安全。不要连接不信任的 host
或运行不信任的程序。

## 会话与限制

### 默认有效期多久？能延长吗？

默认 30 分钟，CLI 接受 1 秒到 2 小时之间的值，例如：

```sh
ttybeam share --ttl 45m
```

当前不能中途续期。需要更长时间请重新创建会话。TTL 从 host 建立房间时开始，不因 viewer
活动而延长。

### 最多几个人看？

一个 host，最多 8 个 viewer。第 9 个连接会被 relay 拒绝并返回 `room_full`。

### 为什么 viewer 不能改窗口大小？

协议不发送 viewer resize。host 的本地 PTY 尺寸是唯一真相，这样远端不会把 host 终端挤变形。
手机屏幕较窄时，可能需要滚动或横向查看宽输出。

### host 合盖、断网或退出会怎样？

host 与 relay 断开后房间会尽快关闭，viewer 无法重连到已结束的会话。异常网络分区下，关闭
事件依赖平台尽快送达，不承诺物理瞬时。

### TUI/全屏应用重连后为什么画面不完整？

重连回放的是 host ring buffer 里的原始 PTY 字节。vim、htop、lazygit 等程序可能有 alternate
screen、内部模型、未重绘区域或丢失的按键；原始字节回放不保证恢复应用的完整状态。

需要可靠结果时，重新打开程序或新建会话。

### viewer 能看到以前的历史吗？

不能看到 TTYBeam 开始分享之前的旧 shell 历史。能看到的是：

- 分享开始后、viewer 加入时 host 保留的最近最多 2 MiB PTY 输出；
- viewer 本地 xterm.js 最多 5000 行可视回滚；
- 之后实时到达的输出。

ring buffer 超出的旧输出不会从 relay 或 host 重新取出。

## 手机、中文与弱网

### 手机能看吗？能输入吗？

能看。移动浏览器打开只读链接即可。需要输入时，必须使用 `--writable` 生成的完整协作链接。
二维码只承载只读链接，不会自动变成可写入口。

输入界面包含 Esc、Tab、Ctrl-C、方向键和常用符号。窄屏下还提供中文输入组合面板。

### 手机中文输入是怎么处理的？

在可写会话中，窄屏输入区会显示“中”按钮。点开后，先在手机输入法里完成拼音/候选组合，
文本进入本地 textarea，再显式点“发送文本”或“发送并回车”。这样避免把输入法的组合态直接
塞进 xterm.js。

最终体验仍取决于手机浏览器、输入法、目标程序是否支持 UTF-8，以及 shell/TUI 自己的按键
处理。不能保证所有中文 IME 在所有应用里完全一致。

### 弱网能用吗？

终端字节流通常比整屏视频占用更少，但“少流量”不等于“稳定连接”。WSS 仍会受丢包、延迟、
代理、DNS 和 TLS 干扰。

viewer 断线后会退避重连；host 仍在且房间未过期时，会重新发送 `meta` 和最近 PTY 回放。
host 已退出或 TTL 到期时，重连不能恢复会话。手机浏览器切后台也可能被系统暂停，需要回前台
后重试。

### 在中国大陆能稳定使用吗？

**不承诺。** 默认公共 relay 使用 `workers.dev`，在中国大陆可能遇到 DNS/TLS 干扰、运营商
或企业网络拦截、跨境延迟和丢包。绑定自定义域名或自托管到自己的 Cloudflare 账号，也不保证
大陆可达，必须在目标城市、运营商和移动网络里实测。

Cloudflare 的中国大陆网络属于单独的企业和合规方案，普通免费账号或自定义域名不能替代。
TTYBeam 没有中国大陆 SLA。

### 公司网络连不上怎么办？

先区分是哪一段失败：

1. viewer 页面能否加载；
2. 浏览器能否建立到 relay 的 WSS；
3. host 能否连接同一个 relay；
4. relay 的 `/healthz` 是否可达。

企业代理、TLS 检查、DNS 策略和 WebSocket 限制都可能中止连接。请遵守组织的网络和合规政策；
不要为了绕过限制而隐藏流量。

## 安装与自托管

### `brew install` 找不到 formula 怎么办？

Tap 可能尚未发布或尚未同步。先确认 Releases/Tap 当前状态，再改用 curl 脚本或源码构建：

```sh
curl -fsSL https://raw.githubusercontent.com/tigerroarm/ttybeam/main/install.sh | sh
```

或：

```sh
git clone https://github.com/tigerroarm/ttybeam.git
cd ttybeam
make build
```

### curl 安装为什么失败？

脚本要求 GitHub Release 已经有 `v0.1.0` 或 latest 版本，并且存在当前平台的
`ttybeam_<version>_<os>_<arch>.tar.gz` 与 `SHA256SUMS`。仓库中的 CLI 版本是 `0.1.0`，
但文档不保证此刻发布已经完成。没有 release 时脚本会报“无法确定最新版本”或下载失败。

### 可以自托管吗？

可以。relay 是 Cloudflare Workers + Durable Objects，viewer 是静态站点。你可以部署到自己的
Cloudflare 账号、绑定自己的域名，并让 CLI 通过 `TTYBEAM_RELAY` / `TTYBEAM_VIEWER` 使用它们。

步骤见 [self-hosting.md](self-hosting.md)。

### 自托管后还需要改什么？

至少两处：

- viewer 的 `site/public/config.js` 必须指向你的 `wss://.../ws`；
- CLI 必须通过 `TTYBEAM_RELAY` 和 `TTYBEAM_VIEWER` 生成正确入口。

任何一边仍指向公共地址，都可能出现“页面打开但连不上”或“房间不在该 relay”的问题。

### 免费额度够用吗？

低流量体验通常够，但具体取决于 Cloudflare 当前免费额度、WebSocket 建连、入站消息、TTL
alarm 和 Durable Object 用量。额度可能调整，且免费计划没有 SLA。

需要高并发、长期会话、合规留存或稳定服务时，应使用自己的账号、监控和合适的付费计划。

### 有 SLA 吗？

没有。项目处于 `0.x`，公共 relay 和自托管示例都不承诺可用性、地区覆盖、延迟、数据保留或
恢复目标。

### TTYBeam 是 Wave Terminal 官方项目吗？

不是。它是独立项目，受 Wave 对 block、PTY、RPC 和终端事件的启发；当前不是 Wave 原生插件，
也不能接管 Wave 已有 terminal block。详见 [wave.md](wave.md)。

## 反馈

一般 bug 和功能建议请使用 GitHub issue，并去掉真实链接、secret 和终端中的敏感数据。
安全问题不要公开披露，请走私密报告：

<https://github.com/tigerroarm/ttybeam/security/advisories/new>

更多边界和报告要求见 [security.md](security.md) 与根目录 [SECURITY.md](../SECURITY.md)。
