# TTYBeam · 终端光束

<p align="center">
  <img src="site/public/brand/og.png" alt="TTYBeam — 共享终端，不共享屏幕。" width="100%">
</p>

[![CI](https://github.com/tigerroarm/ttybeam/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/tigerroarm/ttybeam/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Wire protocol](https://img.shields.io/badge/wire%20protocol-v1-7cffb2.svg)](PROTOCOL.md)

> **共享终端，不共享屏幕。**<br>
> **Share the terminal, not the screen.**

**All you need is a terminal.**

TTYBeam 用一条命令启动一个**新的**终端会话，把链接递给别人；对方用浏览器或手机查看，
需要时再通过单独的协作链接输入。它共享的是终端字节，不是整块桌面。

终端数据帧在 host 与 viewer 之间端到端加密，relay 只做房间、presence 和密文转发。
这并不代表 relay 什么都看不到：房间 ID、连接时间、流量、认证哈希等元数据仍然可见。

[30 秒上手](#30-秒快速开始) · [安全模型](#安全模型) · [限制](#先读这些限制) · [文档](#文档导航) · [English](#english)

## 为什么做 TTYBeam

临时找人看一条命令、排一个部署问题，常见的路径不是太重，就是太宽：

- 屏幕共享会把桌面、通知、窗口标题和无关内容一起带出去；
- 让对方直接 SSH 进来，往往要临时处理网络、账号和客户端；
- 在手机上临时检查一个会话，终端客户端和软键盘体验未必顺手；
- 贴日志会丢失交互上下文，也没办法让对方在同一个 PTY 里继续操作。

TTYBeam 聚焦一个很窄的动作：**开一个新的终端会话，发链接，让对方只看或明确接管这个会话。**
它不是通用远程运维平台，也不是 Wave Terminal 的官方功能。

## 核心差异

- **共享终端，不共享屏幕。** 不传桌面视频，不把通知和 GUI 内容发出去。
- **默认只读。** `ttybeam share` 只生成输出链接；只有显式加 `--writable` 才会生成输入密钥和协作链接。
- **浏览器即 viewer。** 对方不需要先装 SSH 客户端；手机浏览器也能打开只读现场，窄屏下提供输入法组合面板和快捷按键。
- **窄数据面。** relay 不理解 ANSI、PTY 或命令内容，只转发 AES-256-GCM 密文和控制消息；可自托管到自己的 Cloudflare 账号。
- **边界明确。** 只分享新启动的 PTY/命令，不挂接已有 shell；TUI 重连不承诺恢复完整内部状态。

## 30 秒快速开始

以下步骤从“已经安装”开始。安装本身取决于 Tap 或 GitHub Release 的当前发布状态。

```sh
# 默认只读：启动一个新的 $SHELL 并打印分享链接
ttybeam share
```

把终端打印的链接发给对方，或让对方扫描只读二维码。会话默认 30 分钟结束。
需要远端输入时，另开一个协作会话：

```sh
# 高风险：协作链接等同于把当前 shell 的输入权限交给对方
ttybeam share --writable
```

运行指定命令，而不是默认 `$SHELL`：

```sh
ttybeam share --ttl 45m --name "部署排障" -- bash -l
```

在 host 本地按 `Ctrl-]`、退出 shell，或等到 TTL 到期都会结束会话。`Ctrl-C` 会被转发给
被分享的 shell，用于中断当前命令，不会结束分享。

### 安装

官网当前主推 Homebrew：

```sh
brew install tigerroarm/tap/ttybeam
```

Tap 是否已经可用、是否已有对应版本，以仓库和 Tap 的实际状态为准。若命令暂时返回
“找不到 formula”，用下面的兜底方式，不要把安装失败误判成 CLI 故障。

curl 脚本会从 GitHub Releases 下载对应的 `ttybeam_<version>_<os>_<arch>.tar.gz` 和
`SHA256SUMS`，校验后安装到 `~/.local/bin`：

```sh
curl -fsSL https://raw.githubusercontent.com/tigerroarm/ttybeam/main/install.sh | sh
```

这条命令需要 `v0.1.0` 或 `latest` GitHub Release 已经存在，并且包含当前平台归档。
仓库中的 CLI 版本是 `0.1.0`；如果 Releases 没有可下载资产，脚本会失败，请直接源码构建。

源码构建：

```sh
git clone https://github.com/tigerroarm/ttybeam.git
cd ttybeam
make build
./bin/ttybeam --version
```

当前安装脚本覆盖 macOS/Linux 的 amd64、arm64。Windows 原生环境暂不支持，只能在 WSL 中运行。

## 它怎样工作

```text
┌──────────────── host ────────────────┐
│ ttybeam CLI                          │
│   ├─ 启动一个新的 PTY（不是已有 shell）│
│   ├─ 本地终端照常显示                  │
│   ├─ 内存 ring buffer（最近 2 MiB）    │
│   └─ AES-256-GCM 密文帧                │
└──────────────────┬───────────────────┘
                   │ WSS
                   ▼
┌──────────── relay（可选自托管）────────┐
│ Cloudflare Worker + Durable Object     │
│ 房间 / auth hash / presence / TTL      │
│ 转发密文，不解析终端内容                │
└──────────────────┬───────────────────┘
                   │ WSS
                   ▼
┌──────────── viewer（浏览器/手机）───────┐
│ xterm.js                               │
│ 解密输出、显示、可选加密输入             │
└────────────────────────────────────────┘
```

host 先连接 relay，再启动 PTY。viewer 连上后收到当前 `meta` 和最多 2 MiB 的原始 PTY 回放，
之后接收实时输出。只读链接没有输入密钥；协作链接额外包含 `in_secret`。

## 安全模型

- host 本地生成 `out_secret`；协作会话再生成独立的 `in_secret`。
- 密钥放在链接的 `#` fragment 中。fragment 不会作为 HTTP 请求的一部分发给站点服务器；
  viewer 读取后会立即用 `history.replaceState` 从地址栏移除，但页面 JavaScript、浏览器扩展、
  截图、聊天记录和剪贴板仍可能看到完整链接。刷新页面必须重新打开原链接。
- relay 收到的是 `out_secret` 的 SHA-256 哈希 `auth`，以及密文数据帧；它无法从哈希推导
  `out_secret`，也无法解密终端内容。
- 权限由 host 的密钥能力决定，不由 relay 判断。只读 viewer 不持有 `input_key`；host 会丢弃
  无法用输入密钥验证的输入帧。
- relay 为每次 viewer 连接分配临时 `viewer_id`；输入和输出帧带认证序号。host 拒绝重复、
  倒退或未知身份的可写输入，突发事件按 viewer 定向回放，不再让所有已有 viewer 清屏重放。
- 协作链接不是“允许控制”的礼貌提示，而是当前 shell 的写权限。shell 能读写的文件、环境和
  凭据，协作方通常也能触达。
- TTYBeam 不是沙箱，也不会对终端输出做脱敏。终端里打印出来的密码、token 和私有日志，
  只读 viewer 同样能看到。

完整的威胁模型和操作建议见 [docs/security.md](docs/security.md)。

## 先读这些限制

- **只分享新启动的 PTY 或命令。** 不能附着到已有进程、已有 shell，也不能直接接管 Wave
  Terminal 中已经存在的 terminal block。可在新 PTY 里运行目标命令，但不会继承旧终端的内部状态。
- **当前不是 Wave 原生插件。** TTYBeam 是独立项目，也是未来可能的插件候选；没有已经完成的
  Wave 原生集成。
- **TUI/全屏应用不保证完整恢复。** xterm.js 能重放大部分屏幕字节，但重连不能承诺恢复任意
  TUI 的内部状态、未发送的按键或程序私有的界面数据。
- **Windows 仅 WSL。** 原生 Windows 没有受支持的 host 运行方式。
- **单 host、最多 8 个 viewer、默认 TTL 30 分钟，最大 2 小时。** viewer 不能改 host 的
  PTY 尺寸；host 终端尺寸是唯一真相。
- **relay 能看到元数据。** 应用层可见房间 ID、临时 viewer ID、连接时间、流量大小、auth
  hash、角色和 presence；Cloudflare 还可能按平台策略处理网络与 trace 元数据。终端内容
  不应出现在这些元数据里。
- **不保证中国大陆可达。** `workers.dev` 可能被 DNS/TLS 干扰、被运营商或企业网络拦截，
  也可能只有很高的跨境延迟。自托管或绑定自定义域名也不是大陆稳定可用的承诺，必须实测。
- **没有 SLA。** 这是 `0.x` 开源项目，公共 relay 适合体验和低流量使用，不提供可用性承诺。

## 和其他方案放在一起看

下表只做粗粒度定位，不作逐项功能矩阵。除 TTYBeam 外的产品，其内部实现、默认安全策略和
完整能力请以各自文档为准；这里不声称已经审计过它们。

| 方案 | 典型定位 | 与 TTYBeam 的边界 |
| --- | --- | --- |
| [tmate](https://github.com/tmate-io/tmate) / [upterm](https://github.com/owenthereal/upterm) / [sshx](https://github.com/ekzhang/sshx) | 终端分享或远程协作 | 同为终端协作方向，但各产品的传输加密、默认权限、托管方式和客户端体验不同。TTYBeam 当前强调的是新 PTY、浏览器 viewer、默认只读和独立协作链接。 |
| SSH / tmux | 长期远程登录、会话持久化 | SSH 解决受控远程访问，tmux 解决会话存活与复用。TTYBeam 是短时分享一个新 PTY，不替代持久会话，也不能挂接已有进程。 |
| 屏幕共享 | 共享整块桌面或 GUI | TTYBeam 只共享终端字节；不能查看浏览器、编辑器或图形程序。终端流量通常比屏幕视频小，但网络是否可用仍取决于链路。 |
| [Orca](https://orca.dev/) | 更完整的 agent 开发环境 | Orca 的公开定位更广，包含 agent 与终端工作流；TTYBeam 只负责把一个新 PTY 递给浏览器，不管理 agent、任务或工作区。这里只作设计参考。 |
| [T3 Code](https://t3.codes/) | 面向编码 agent 的控制面 | T3 Code 的公开定位是更上层的 agent 控制产品；TTYBeam 是更底层的通用终端分享工具。未验证其具体内部实现，也不作功能优劣判断。 |

如果你需要长期访问、细粒度角色、持久会话或完整的 GUI 协作，应选择更合适的成熟工具，
而不是把 TTYBeam 当成万能远程桌面。

## 常用命令与配置

```sh
# share 的别名
ttybeam host

# 强制只读；默认就是只读
ttybeam share --read-only

# 自定义有效期和 relay 显示名称
ttybeam share --ttl 1h --name "CI 排障机"

# 不显示终端二维码
ttybeam share --no-qr

# 机器可读输出；stdout 只输出一行 JSON
ttybeam share --json

# 运行一条指定命令
ttybeam share -- bash -lc 'npm test'
```

CLI 支持：

- `TTYBEAM_RELAY`：relay WebSocket 地址，也可用 `--relay` 覆盖。
- `TTYBEAM_VIEWER`：viewer 站点基址；用于生成分享链接。当前没有 `--viewer` 参数。

```sh
TTYBEAM_RELAY=wss://relay.example.com/ws \
TTYBEAM_VIEWER=https://viewer.example.com \
ttybeam share
```

自托管时还要让 viewer 的 `site/public/config.js` 指向同一个 relay。步骤见
[docs/self-hosting.md](docs/self-hosting.md)。

## 文档导航

| 文档 | 内容 |
| --- | --- |
| [快速开始](docs/quickstart.md) | 安装、首次分享、手机使用、弱网与故障排查 |
| [安全说明](docs/security.md) | 威胁模型、密钥流转、fragment、relay 元数据、可写风险 |
| [自托管](docs/self-hosting.md) | Cloudflare Workers/DO relay、viewer 站点、自定义域、免费额度 |
| [FAQ](docs/faq.md) | 常见误解、限制、中文输入、移动端与大陆网络 |
| [Wave Terminal](docs/wave.md) | 致谢、当前关系、为什么不能接管已有 block、未来集成前提 |
| [协议](PROTOCOL.md) | v1 wire protocol、房间规则、加密帧与重连回放 |

安全漏洞报告方式见 [SECURITY.md](SECURITY.md)。

## 开发与测试

CLI 目标 Go 版本见 `go.mod`（当前 Go 1.26，并要求已修复安全问题的 1.26.11+）。viewer 和 relay
需要 Node.js 22；relay 明确要求
Node.js `>=22.12`。

```sh
# CLI
go test ./...
go vet ./...
go build -trimpath -o bin/ttybeam ./cmd/ttybeam

# site + viewer
cd site
npm ci
npm run check
npm run build

# relay
cd ../relay
npm ci
npm run check
```

真实 PTY 行为还需要手动验证，单测不能代替浏览器与 relay 的联合调试。自托管和本地开发步骤
见 [docs/self-hosting.md](docs/self-hosting.md)。

## 贡献

欢迎先开 issue 描述具体场景，再提交范围清楚的 PR。涉及协议、加密或权限边界的改动，请先讨论。
不要提交真实协作链接、secret、终端输出、`.env` 或构建产物。

- 贡献指南：[CONTRIBUTING.md](CONTRIBUTING.md)
- 行为准则：[CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)
- 私密安全报告：[GitHub Security Advisories](https://github.com/tigerroarm/ttybeam/security/advisories/new)

## 致谢

感谢 **Wave Terminal** 团队和 [wavetermdev/waveterm](https://github.com/wavetermdev/waveterm)。
TTYBeam 对 block、PTY、RPC 与终端事件的思考受到 Wave 启发，并沿用了“把窄数据面做好”的
工程取舍。TTYBeam 不是 Wave 官方项目、官方插件或 Wave 团队背书的产品。

## License

[Apache-2.0](LICENSE)

---

## English

TTYBeam is a small, self-hostable terminal-sharing tool. Run `ttybeam share`, send the
link, and another person can watch in a browser; `--writable` creates a separate
collaboration link with input access.

It shares a **newly started PTY**, not your existing shell or your screen. Terminal
data is end-to-end encrypted with AES-256-GCM; the relay still sees room, auth-hash,
timing and traffic metadata. It supports one host, up to 8 viewers, a 30-minute
default TTL (2-hour maximum), and macOS/Linux/WSL hosts only. There is no mainland
China availability guarantee and no SLA. Start with [docs/quickstart.md](docs/quickstart.md)
or read [docs/security.md](docs/security.md).
