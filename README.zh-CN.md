# TTYBeam

[English](README.md) | 简体中文

**在任何设备上，接着用这组终端。**

TTYBeam 把同一组终端面板放进浏览器，也能放进另一个 Wave 窗口。默认能输入，能切换面板、跑命令，也能新建终端。这次分享创建的终端可以从浏览器关掉。终端进程留在发起分享的电脑上，桌面画面不会传过去。

```sh
# 新建一个 TTYBeam 终端工作区
ttybeam

# 分享 Wave 里已经打开的终端面板
ttybeam wave share
```

命令会打印一条链接。用浏览器打开，或者在另一个 Wave 窗口里用 `ttybeam wave join` 打开同一条链接。两个 Wave 窗口看到的是同一组终端。发起分享的程序要一直运行；停掉进程或等到链接过期，链接就失效。

<p align="center">
  <img src="site/public/brand/og-zh.png" alt="浏览器里的 TTYBeam 终端工作区" width="100%">
</p>

[![CI](https://github.com/tigerroarm/ttybeam/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/tigerroarm/ttybeam/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Wire protocol](https://img.shields.io/badge/wire%20protocol-v1-6fbf8b.svg)](PROTOCOL.zh-CN.md)

## 两种用法

### 独立模式

`ttybeam` 会新建一套由 TTYBeam 管理的终端工作区，默认先开一个终端会话。拿到能操作的链接后，可以在浏览器里继续新建终端。

```sh
ttybeam
ttybeam share                 # 和上一行相同
ttybeam share -- bash -l      # 启动指定命令
ttybeam share --read-only     # 只能查看
```

独立模式只管理它自己启动的进程。要使用已经开在 Wave 里的终端，用下面的 Wave 模式。

### Wave 模式

在 Wave 的终端面板里运行：

```sh
ttybeam wave share
```

TTYBeam 会把当前 Wave 工作区里其他终端面板接进来。运行 `ttybeam wave share` 的那个面板会排除，免得把执行分享命令的终端也发出去。浏览器里每个标签都对应一个真实的 Wave 面板，可以切换，也可以直接输入命令。

点“新终端”会在 Wave 里创建一个真实的终端面板，并启动对应的终端进程。浏览器可以关闭这次分享创建的面板；原本就存在的 Wave 面板不会被浏览器删掉。

要在另一个 Wave 窗口里打开同一个分享：

```sh
ttybeam wave join 'https://ttybeam.pages.dev/t/<room>#k=...&i=...' --split right
```

`--split` 支持 `right`、`down` 和 `tab`。完整链接会写进 Wave 的本地 Web 面板配置，`#` 后面的密钥也在里面，要把这个面板当成密码一样保护。

Wave 模式通过 `WAVETERM_JWT` 连接 Wave 的本地 RPC。这套桥接在 Wave 0.14.5 上验证过，依赖该版本的 RPC 形状；它不是公开的 Wave 插件 API，Wave 升级后可能失效。

## 安装

Homebrew：

```sh
brew install tigerroarm/tap/ttybeam
```

安装脚本：

```sh
curl -fsSL https://raw.githubusercontent.com/tigerroarm/ttybeam/main/install.sh | sh
```

脚本会下载最新的 GitHub Release，用 `SHA256SUMS` 校验压缩包，再安装到 `~/.local/bin`。
安装脚本会跟随系统语言，也可以用 `TTYBEAM_LANG=en` 或 `TTYBEAM_LANG=zh` 指定。

从源码构建：

```sh
git clone https://github.com/tigerroarm/ttybeam.git
cd ttybeam
make build
./bin/ttybeam --version
```

TTYBeam 可以在 macOS、Linux 和 WSL 中的 Windows 上运行。浏览器要支持 WebSocket 和 WebCrypto。

## 浏览器里能做什么

一条链接对应一个工作区，每个终端会显示成一个标签。能操作的链接可以输入、切换终端、新建终端，也能关闭带关闭按钮的终端。`--read-only` 只能观看和切换，不能输入或改动工作区。

用浏览器接收时不需要安装任何东西；用 `wave join` 时，那台电脑需要先装好 Wave 和 TTYBeam。链接要通过可信渠道发送，不要贴到公开 issue、截图或日志里。

## 安全

能操作的链接等同于远程终端权限。拿到链接的人可以在每个被分享的终端里，以主机用户的身份执行命令、读取文件、使用该用户能访问的凭据，并修改该用户有权修改的内容。

终端数据在主机和浏览器之间使用 AES-256-GCM 加密。HKDF-SHA256 从链接里的秘密分别派生输出密钥和输入密钥。中继只转发密文和连接元数据，不能解密终端内容，也拿不到终端密钥或 `WAVETERM_JWT`。

独立模式下，TTYBeam 新建自己的终端进程。Wave 模式下，能操作的分享拿到的是真实 Wave 终端，这些终端的环境里通常有 `WAVETERM_JWT`，对方可以像查看其他环境变量一样把它打印出来。TTYBeam 不会主动把这个值发给中继或浏览器，但能操作的 Wave 分享仍要按“把本机 Wave 会话交给对方操作”的风险来对待。

完整链接就是访问凭据。项目没有账号，也没有按人或按终端分配的权限，收回某个人的访问只能结束整个分享。

项目没有第三方安全审计，也没有安全响应时间承诺。威胁模型见 [安全说明](docs/security.md)，漏洞报告方式见 [SECURITY.zh-CN.md](SECURITY.zh-CN.md)。

## 自托管

公共中继不需要配置，但没有可用性承诺，在中国大陆也可能很慢或被阻断。

使用自己的中继和浏览器站点：

```sh
export TTYBEAM_RELAY="wss://relay.example.com/ws"
export TTYBEAM_VIEWER="https://viewer.example.com"
ttybeam
```

浏览器站点也要在 `site/public/config.js` 里指向同一个中继。完整步骤见 [自托管说明](docs/self-hosting.md)。

中继可以放在 Tailscale 可达的机器上，也可以放在 Cloudflare Tunnel 或其他可信的 TLS 反向代理后面。TTYBeam 没有内置 Tailscale 开关；主机和浏览器站点指向同一个 TLS 地址就可以。

## 使用边界

- 一个工作区最多分享 24 个终端，同时最多 8 个浏览器连接。
- 独立模式先提供一个由主机管理的终端。浏览器可以关闭自己新建的终端。
- 浏览器不能关闭 Wave 原有面板。分享创建的 Wave 面板可以从浏览器关闭；结束分享时，这些面板也会被删除。
- TUI 和全屏程序重连后可能无法完整恢复。TTYBeam 回放原始终端输出，不保存应用内部状态。
- 主机必须在线，分享结束后不能恢复原会话。
- 没有账号体系，也没有审计日志。
- 原生 Windows 不能作为主机，请使用 WSL。

## 文档

| 文档 | 内容 |
| --- | --- |
| [快速开始](docs/quickstart.md) | 安装、发起分享、Wave 模式、手机使用 |
| [Wave 集成](docs/wave.md) | 现有面板、两个 Wave 窗口、版本限制 |
| [安全说明](docs/security.md) | 密钥、链接片段、中继元数据、Wave JWT 风险 |
| [自托管](docs/self-hosting.md) | Cloudflare 中继、浏览器站点、Tailscale 和私有网络 |
| [常见问题](docs/faq.md) | 常见问题与限制 |
| [协议](PROTOCOL.zh-CN.md) | v1 数据格式 |

## 开发

需要 Go 1.26.11 或更高版本。网站和中继使用 Node.js 22，其中中继需要 22.12 或更高版本。

```sh
go test ./...
go vet ./...
go build -trimpath -o bin/ttybeam ./cmd/ttybeam

cd site
npm ci
npm run check
npm run build

cd ../relay
npm ci
npm run check
```

Wave 桥接已在 Wave 0.14.5 上手动验证。CI 用模拟的本地 RPC socket 测试协议，
因为托管 runner 上装不了 Wave 桌面应用。

## 许可证

[Apache-2.0](LICENSE)
