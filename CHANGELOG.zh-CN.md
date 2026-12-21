# TTYBeam 更新记录

[English](CHANGELOG.md) | 简体中文

本项目遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，
版本号遵循 [Semantic Versioning](https://semver.org/lang/zh-CN/)。

## [Unreleased]

### 新增

- 主机可以按 Ctrl-\ 切换到浏览器新建的终端。
- 在 tmux 里运行 `ttybeam attach`，可以分享当前窗口中的其他面板。

### 修复

- 第一个 shell 退出时，如果还有其他终端，分享继续保留。
- 浏览器新建终端时按查看页尺寸创建；主机窗口变化不再改这个新终端的大小。
- 主机中继断开后，继续重试恢复，时长与中继保留房间的一分钟一致。
- 安装脚本在无法判断最新版本时，不再提示固定安装旧的 0.3.2。
- 手机横屏时仍显示快捷键和输入面板，并让终端保持在屏幕键盘上方。
- 窄屏查看页在 tmux 分享里新建面板时，按查看页宽度创建，不改其他已分享面板的大小。

## [0.3.4] - 2026-12-21

### 修复

- 主机与中继的连接断开后，短暂保留房间，并且只有该主机进程可以恢复。
- 重连只回到已经保存该房间的中继；主机在重连期间结束分享时，房间会马上关闭。
- 主机暂时离开时，查看页暂停输入，主机回来后再恢复。
- 主机可以按 Ctrl-^ 重新显示分享链接。
- 页面重新可见，或从往返缓存恢复时，查看页会马上重连。

## [0.3.3] - 2026-12-21

### 修复

- viewer 加入或中继变慢导致主机发送队列积压时，不再结束整次分享。
- 主机关闭中继连接前先送出 `session/ended`。
- 默认 `workers.dev` 入口不可达时，回退到文档中的自定义域中继。
- 公共默认入口改为当前可用的自定义域中继，`workers.dev` 留作备用。部署成功后，`workers.dev` 健康检查仍可能返回 Cloudflare 错误 1101。
- 手动重试时保留输出序号高水位；`room_closed` / `room_expired` 显示为工作区已结束。
- 拒绝中继无法接受的主机名，并把不足一秒的 TTL 对齐到整秒。
- 主机窗口变化时同步调整所有本地 PTY；先订阅 Wave 面板再取快照；粘贴恢复时保留 Wave embed 和语言参数。
- 无法确认 attach 所在 Wave 面板时拒绝分享；关闭终端时不再和输入写入打架。
- 查看页稍后重连时重新尝试可用的公共中继；房间尚未就绪时最多再试两次。
- 手机可以横向滚动较宽的主机终端；状态提示不再挡住快捷键；并增加粘贴以及 Ctrl-D、Ctrl-Z、Ctrl-L。
- 新建终端时不再抢走其他查看者当前正在看的标签。
- 说明 Ctrl-] 结束分享，Ctrl-C 发给共享终端。
- 刷新后在重新贴回原链接之前，不再把查看页标成只读。

## [0.3.2] - 2026-12-11

### 修复

- 刷新终端查看页后，提示粘贴原分享链接即可恢复；不保存密钥。
- 使用 Go 1.26.12 重新构建 CLI，并更新 x/net 至 v0.64.0。

## [0.3.1] - 2026-12-10

### 修复

- 主机工作区就绪后再启用输入，重连后恢复当前终端。
- 大量输出时减轻浏览器卡顿，慢网下优先显示短历史。
- 明确区分控制链接和只读链接，补回链接缺失的片段时不保存密钥。

## [0.3.0] - 2026-12-09

### 新增

- TTYBeam 改成终端优先。`ttybeam`、`ttybeam --shell bash|zsh|fish` 和
  `ttybeam share -- <命令>` 都能启动通用的远程终端工作区。
- `--shell` 会同时作用于第一个终端和之后在浏览器里新建的终端。
- `ttybeam attach` 是接入“已经开着的终端”的通用入口。第一个适配器是
  Wave Terminal 0.14.5。
- Homebrew 增加 Apple Silicon 和 Intel macOS 的预编译 bottle，安装时直接倒
  bottle，不需要在本机编译，也不要求完整的 Command Line Tools。

### 变更

- 主要使用路径改为 Bash、Zsh、Fish 或任意命令。Wave 只作为接入已有面板的
  可选适配器，不再是产品主入口。
- `ttybeam wave share` 继续保留，是 `ttybeam attach` 的兼容别名；两个 Wave
  窗口同步仍可使用 `ttybeam wave join`。
- 官网、README、快速开始、FAQ、安全说明和自托管说明全部改成先讲通用终端工作区。

### 修复

- 在浏览器里新建的终端会继续使用 `--shell` 选定的 shell，不会退回默认 `$SHELL`。
- Homebrew 在有匹配 bottle 时不再误走源码编译检查。

## [0.2.0] - 2026-12-08

### 新增

- `ttybeam wave share` 接入当前 Wave 工作区已有的终端面板，排除运行桥接命令的面板。
  浏览器可以切换和输入这些真实 Wave 面板，也能新建真实 Wave 终端。
- `ttybeam wave join` 在第二个 Wave 窗口里创建 Web 面板，支持 `right`、`down` 和
  `tab` 三种打开方式；两个 Wave 窗口可以同时操作同一组终端。
- 一条链接暴露多个终端，浏览器以标签页展示；可写链接可以创建、切换、输入终端，并关闭
  分享创建的可关闭终端。
- `--read-only` 生成只看权限的工作区链接，不开放输入、新建或关闭操作。
- 英文 / 简体中文双语官网、完整协议、自托管和安全说明。
- GitHub Actions 覆盖测试、竞态检查、漏洞扫描、站点构建、中继 dry-run、发布打包和
  Cloudflare 部署。

### 变更

- 分享默认可写，模式从“单个只读终端”改为“可操作的多终端工作区”。
- 一个工作区最多 24 个终端和 8 个浏览器连接；独立模式初始终端和 Wave 原有面板不能从
  浏览器单独关闭。
- Wave 桥接按 Wave 0.14.5 实测，使用 Wave 内部 RPC，不作为稳定公开插件 API 承诺兼容。
- 命令行、README、官网和文档重写为中英文独立版本，默认分享不再要求额外加 `--writable`。
- CLI 帮助、终端面板和安装脚本会跟随 `LC_ALL`、`LC_MESSAGES` 或 `LANG` 切换英文和中文，
  默认使用英文；安装脚本也可用 `TTYBEAM_LANG` 指定。

### 安全

- 终端数据使用 AES-256-GCM；HKDF-SHA256 从链接秘密分别派生输出和输入密钥。
- 中继只转发密文和控制消息，拿不到终端内容或 `WAVETERM_JWT`。
- 密钥仅放在链接的 `#` 片段。普通浏览器页面读取后立即从地址栏移除；`wave join` 创建的
  Wave 内嵌页面会保留完整链接，因为 Wave 会把 URL 写回本地面板配置。
- 只读链接不生成输入密钥；可写链接拥有工作区内每个终端的输入和会话操作权限。
- 可写 Wave 分享仍可能让对端通过 shell 环境读取 `WAVETERM_JWT`；文档将该风险与本地
  控制 Wave 会话等同说明。
- 浏览器连接获得中继分配的临时身份；输入和输出帧使用认证序号，拒绝重复或倒退帧。
- 新连接先收到绑定当前随机身份的定向 `workspace` 锚帧，再收到每个终端的 `meta` / 快照；
  回放不会让已有浏览器清屏或重复接收。
- 每个终端分别维护最多 2 MiB 的终端回放缓冲；Wave 接入快照默认最多 512 KiB。
- 大段粘贴按 UTF-8 边界分片，避免超过中继单帧上限。
- 移动端按可用宽度调整 xterm 字号，不缩放 DOM；长行可完整选择/复制，不横向溢出，
  且不修改主机终端尺寸。
- 浏览器自动重连保留已接受的输出高水位，降低恶意中继用旧首帧扰乱重连的风险。
- 主机使用有界异步发送队列；中继上行拥塞时结束整个工作区并保护本地终端，避免阻塞终端。

## [0.1.0] - 2026-12-06

### 新增

- 一条命令把真实 PTY 分享到浏览器。
- 只读链接与显式可写分享链接。
- AES-256-GCM 端到端加密，relay 转发密文和控制消息。
- Cloudflare Workers + Durable Objects relay。
- xterm.js 浏览器 viewer，支持移动端软键盘和断线重连。
- 英文 / 简体中文双语官网、完整协议与自托管说明。
- host 本地按 `Ctrl-]` 可立即结束分享；`Ctrl-C` 仍原样发送给被分享的 shell。

### 安全

- secret 仅放在 URL fragment。
- viewer 读取 fragment 后立即从地址栏移除，刷新页面需要重新打开原链接。
- 默认只读，协作输入必须显式开启。
- viewer 不发送 resize，不改变 host 本地终端尺寸。
- viewer 连接获得 relay 分配的临时身份；输入和输出帧使用认证序号，拒绝重复/倒退帧。
- 新 viewer 的 `meta` / snapshot 使用定向回放，避免让已有 viewer 清屏并重复接收全量回放。
- viewer 每次连接必须先验证一条绑定当前随机身份的定向 `meta` 锚帧，之后才处理广播。
- 大段粘贴按 UTF-8 边界分片，避免超过 relay 单帧上限。
- 移动端按可用宽度调整 xterm 字号，不缩放 DOM；长行可完整选择/复制，不横向溢出，
  且不修改 host PTY 尺寸。
- 浏览器自动重连保留已接受的输出高水位，降低恶意 relay 用旧首帧扰乱重连的风险。
- host 使用有界异步发送队列；relay 上行拥塞时结束会话并保护本地 PTY，而不是阻塞 shell。

[0.3.4]: https://github.com/tigerroarm/ttybeam/releases/tag/v0.3.4
[0.3.3]: https://github.com/tigerroarm/ttybeam/releases/tag/v0.3.3
[0.3.2]: https://github.com/tigerroarm/ttybeam/releases/tag/v0.3.2
[0.3.0]: https://github.com/tigerroarm/ttybeam/releases/tag/v0.3.0
[0.2.0]: https://github.com/tigerroarm/ttybeam/releases/tag/v0.2.0
[0.1.0]: https://github.com/tigerroarm/ttybeam/releases/tag/v0.1.0
