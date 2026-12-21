# TTYBeam

[English](README.md) | 简体中文

**开一组终端，人在哪都能接着用。**

TTYBeam 让 Bash、Zsh、Fish 或任意命令继续跑在你的电脑上，再把一组能操作的终端放进浏览器。换台电脑或手机打开链接，就能输入命令、切换终端、再开一个。对面拿到的是终端的输入和输出，不是桌面画面。

```sh
ttybeam                 # 启动 $SHELL，打印链接
ttybeam --shell zsh     # 整个工作区都用 Zsh
ttybeam share -- fish   # 也可以直接运行别的命令
```

默认启动后会同时显示两条链接：换设备自己用，打开可操作链接；别人只需看，发只读链接。接收端用浏览器打开，不用装软件，也不用登录。发起分享的程序要一直运行；停掉进程或等到链接过期，链接就失效。

<p align="center">
  <img src="site/public/brand/og-zh.png" alt="浏览器里的 TTYBeam 终端工作区" width="100%">
</p>

[![CI](https://github.com/tigerroarm/ttybeam/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/tigerroarm/ttybeam/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Wire protocol](https://img.shields.io/badge/wire%20protocol-v1-6fbf8b.svg)](PROTOCOL.zh-CN.md)

## 能用来做什么

- 一个浏览器工作区最多放 24 个活着的终端。
- Bash、Zsh、Fish、带自定义启动文件的 shell，以及普通命令行程序都能跑。
- 分享默认能操作；加 `--read-only` 就只能看，不能输入或改动工作区。
- 最多 8 个查看端同时在线，看到的是同一组终端。
- 中转服务器只转发加密后的终端帧，拿不到分享密钥。
- 不用浏览器插件，不抓桌面，也不走远程桌面协议。

每个终端都是发起分享的电脑上的普通 PTY。命令不在沙箱里跑，也不在中转服务器上跑。

## 常用命令

```sh
ttybeam
ttybeam --shell bash
ttybeam --shell zsh
ttybeam --shell fish
ttybeam share -- ssh build-box
ttybeam share --read-only
```

`--shell` 会用于第一个终端，也会用于之后在浏览器里新建的终端。写在 `--` 后面的命令只用于第一个终端。

默认有效期 30 分钟。可以用 `--ttl 45m` 或 `--ttl 2h`，最长两小时。

## 接入已经开着的终端

上面的命令会新建由 TTYBeam 管理的终端。有些终端软件还把已经打开的面板暴露成本地接口，TTYBeam 可以把这些面板也接进来。

当前源码适配 tmux 和 Wave Terminal 0.14.5。最新的 GitHub Release 0.3.4 仍只能接入 Wave；在下一个版本发布前，tmux 请用当前 `main` 的构建。在 tmux 里另开一个辅助面板，然后运行：

```sh
ttybeam attach
```

TTYBeam 会分享当前 tmux 窗口里的其他面板，并跳过运行桥接命令的面板。结束分享后，这些面板继续运行。

在 Wave 的终端面板里运行：

```sh
ttybeam attach
```

TTYBeam 会接入当前 Wave 工作区里的其他终端面板，跳过运行桥接命令的这个面板。能操作的查看端可以切换面板、输入命令，也能新建真正的 Wave 终端。浏览器不能删除 Wave 原有的面板；只有这次分享新建的面板会显示关闭按钮。

兼容命令和两个 Wave 窗口的用法：

```sh
ttybeam wave share
ttybeam wave join 'https://ttybeam.pages.dev/t/<room>#k=...&i=...' --split right
```

`--split` 支持 `right`、`down` 和 `tab`。完整链接连同 `#` 后面的密钥会写进 Wave 的本地面板配置，这个面板要像密码一样保管。

Wave 桥接使用的是 Wave 内部 RPC，不是稳定的公开插件接口；当前按 0.14.5 实测，Wave 升级后可能失效。已经在运行、又没有提供本地控制接口的 shell，TTYBeam 接不进来；请用 `ttybeam` 或 `ttybeam share` 重新开一个。

## 安装

安装脚本：

```sh
curl -fsSL https://raw.githubusercontent.com/tigerroarm/ttybeam/main/install.sh | sh
```

脚本会下载最新的 GitHub Release，用 `SHA256SUMS` 校验压缩包，再安装到 `~/.local/bin`。安装脚本会跟随系统语言，也可以用 `TTYBEAM_LANG=en` 或 `TTYBEAM_LANG=zh` 指定。要安装当前版本，用这条路径。

Homebrew：

```sh
brew install tigerroarm/tap/ttybeam
```

tap 可能落后于最新的 GitHub Release。装完后看一下 `ttybeam --version`。Homebrew 若装到 0.3.2，连不上当前的公共中继；遇到这个版本，改用上面的安装脚本。脚本跑完后，再执行一次 `ttybeam --version`。如果 shell 仍报告 0.3.2，说明 `PATH` 里更靠前的位置还有另一份旧程序。把 `~/.local/bin` 放到前面，或删掉旧的那份，然后再查一次版本。tap 跟上之后，发布里会带 Apple Silicon 和 Intel macOS 的预编译 bottle。如果 Homebrew 仍然尝试从源码构建，先运行 `brew update` 刷新 tap，再装一次。

从源码构建：

```sh
git clone https://github.com/tigerroarm/ttybeam.git
cd ttybeam
make build
./bin/ttybeam --version
```

TTYBeam 可以在 macOS、Linux 和 WSL 里的 Windows 上运行。浏览器要支持 WebSocket 和 WebCrypto。

## 安全

能操作的链接就是远程 shell 权限。拿到链接的人可以在每个被分享的终端里，以主机用户的身份执行命令、读取文件、使用该用户能访问的凭据，并修改该用户有权修改的内容。

终端帧用 AES-256-GCM 加密，HKDF-SHA256 从链接里的秘密分别派生输出密钥和输入密钥。普通浏览器读取后会从地址栏移除 `#` 后面的内容。中转服务器只转发密文和连接元数据，拿不到终端明文，也拿不到分享密钥。

接入 Wave 面板时，`WAVETERM_JWT` 只在发起分享的电脑上用于连接 Wave 本地 socket。TTYBeam 不会把它发给中转服务器或查看端。能操作的查看端仍然可以在真实 Wave shell 里打印环境变量，包括 `WAVETERM_JWT`；这种分享的权限和本机操作 Wave 一样大。

完整链接就是访问凭据。项目不提供账号、按人分配的权限或单个终端权限，结束整场分享才能收回访问。

项目没有第三方安全审计，也没有安全响应时间承诺。威胁模型见 [安全说明](docs/security.md)，漏洞报告方式见 [SECURITY.zh-CN.md](SECURITY.zh-CN.md)。

## 自托管

公共中转不需要配置，但没有可用性承诺，在中国大陆也可能很慢或被阻断。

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
- 分享先提供一个由主机管理的终端。浏览器可以关闭自己新建的终端，不能单独关闭主终端。
- 分享结束后，Wave 原有面板会保留，分享创建的 Wave 面板会被删除。
- TUI 和全屏程序重连后可能无法完整恢复。TTYBeam 回放原始终端输出，不保存应用内部状态。
- 主机必须在线，分享结束后不能恢复原会话。
- 没有账号体系，也没有审计日志。
- 原生 Windows 不能作为主机，请使用 WSL。

## 文档

| 文档 | 内容 |
| --- | --- |
| [快速开始](docs/quickstart.md) | 安装、选择 shell、发起分享、使用查看端 |
| [已有终端：Wave](docs/wave.md) | 接入 Wave 面板、两个 Wave 窗口、版本限制 |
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

Wave 适配器已在 Wave 0.14.5 上手动验证。CI 用模拟的本地 RPC socket 测试协议，因为托管 runner 上装不了 Wave 桌面应用。

## 许可证

[Apache-2.0](LICENSE)
