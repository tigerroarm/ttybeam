# TTYBeam Changelog

本项目遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，
版本号遵循 [Semantic Versioning](https://semver.org/lang/zh-CN/)。

## [0.1.0] - 2026-12-06

### Added

- 一条命令把真实 PTY 分享到浏览器。
- 只读链接与显式协作链接。
- AES-256-GCM 端到端加密，relay 转发密文和控制消息。
- Cloudflare Workers + Durable Objects relay。
- xterm.js 浏览器 viewer，支持移动端软键盘和断线重连。
- 英文 / 简体中文双语官网、完整协议与自托管说明。
- host 本地按 `Ctrl-]` 可立即结束分享；`Ctrl-C` 仍原样发送给被分享的 shell。

### Security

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

[0.1.0]: https://github.com/tigerroarm/ttybeam/releases/tag/v0.1.0
