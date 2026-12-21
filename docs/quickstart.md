# 快速开始

[English](en/quickstart.md) | 简体中文

TTYBeam 把一组活着的终端留在这台电脑上，再给你一个浏览器入口。Bash、Zsh、Fish 或任何命令都能用。查看端拿到的是终端的输入和输出，不是桌面画面。

```sh
ttybeam
```

这条命令会启动 `$SHELL`，连上中转服务器，然后打印链接。用另一台电脑或手机打开链接就能操作。分享默认能输入。

## 安装

安装脚本：

```sh
curl -fsSL https://raw.githubusercontent.com/tigerroarm/ttybeam/main/install.sh | sh
```

脚本会从最新的 GitHub Release 下载当前平台的压缩包，用 `SHA256SUMS` 校验，再安装到 `~/.local/bin`。要安装当前版本，用这条路径。

macOS 和 Linux 也可以用 Homebrew：

```sh
brew install tigerroarm/tap/ttybeam
```

tap 可能落后于最新的 GitHub Release。装完后运行 `ttybeam --version`。Homebrew 若装到 0.3.2，连不上当前的公共中继，请改用安装脚本。脚本跑完后，再执行一次 `ttybeam --version`。如果仍是 0.3.2，说明 `PATH` 里更靠前的位置还有另一份旧程序。把 `~/.local/bin` 放到前面，或删掉旧的那份。如果 Homebrew 仍然尝试从源码构建，先运行 `brew update` 刷新 tap，再试一次。

从源码构建：

```sh
git clone https://github.com/tigerroarm/ttybeam.git
cd ttybeam
make build
./bin/ttybeam --version
```

需要 Go 1.26.11 或更高版本。原生 Windows 不能作为主机，请使用 WSL。

## 选择 shell

默认启动 `$SHELL`。也可以直接指定：

```sh
ttybeam --shell bash
ttybeam --shell zsh
ttybeam --shell fish
```

浏览器里新建的终端也会用这个 shell。如果想直接运行一个命令：

```sh
ttybeam share -- bash -l
ttybeam share -- ssh build-box
ttybeam share -- vim
```

`--` 后面的命令只用于第一个终端。这个进程退出时，如果没有其他终端还开着，分享才结束。

## 分享设置

默认有效期 30 分钟：

```sh
ttybeam --ttl 45m
ttybeam --ttl 2h
```

最长两小时。只让对方看、不开放输入：

```sh
ttybeam --read-only
```

只读分享不生成输入密钥，也不显示新建和关闭终端的操作。

## 使用查看端

浏览器里每个终端占一个标签：

- 点标签切换终端。
- 可以直接输入，手机上也能用快捷控制键。
- 点“新终端”会在主机上再开一个 shell。
- 带关闭按钮的标签来自这次分享新建的终端。
- 主终端会一直保留到分享结束。

多个查看端共用同一个工作区。一次最多 8 个浏览器连接、24 个终端。

## 接入 tmux 或 Wave 里已经开着的终端

上面的命令会新建由 TTYBeam 管理的终端。当前源码可以从 tmux，或从 Wave Terminal 0.14.5 接入已有面板。最新的 GitHub Release 0.3.4 仍只能接入 Wave。

在 tmux 里另开一个辅助面板，然后运行：

```sh
ttybeam attach
```

TTYBeam 会分享当前 tmux 窗口里的其他面板，并跳过运行桥接命令的面板。结束分享后，这些面板继续运行。

在 Wave 的终端面板里运行同一条命令：

```sh
ttybeam attach
```

TTYBeam 会接入当前 Wave 工作区里的其他终端面板，跳过运行桥接命令的这个面板。浏览器可以切换、输入，也能新建真正的 Wave 终端。Wave 原有的面板不显示关闭按钮；这次分享新建的面板可以从远端关闭，分享结束时也会删除。

常用参数：

```sh
ttybeam attach --read-only
ttybeam attach --ttl 45m
ttybeam attach --workspace WORKSPACE_ID
ttybeam attach --exclude BLOCK_ID --exclude ANOTHER_BLOCK_ID
```

`--workspace` 默认取 `WAVETERM_WORKSPACEID`。`ttybeam wave share` 仍然可以用，是兼容别名。

这套桥接使用 Wave 内部 RPC，当前按 0.14.5 实测。它不是稳定的公开插件接口，Wave 升级后可能失效。没有提供本地终端接口的 shell 接不进来，请用 `ttybeam` 或 `ttybeam share` 重新开一个。

## 在第二个 Wave 窗口打开

复制发起端打印的完整链接，在另一台电脑的 Wave 终端里运行：

```sh
ttybeam wave join 'https://ttybeam.pages.dev/t/<room>#k=...&i=...' --split right
```

`--split` 支持 `right`、`down` 和 `tab`。命令会创建一个 Wave Web 面板，连到同一个房间。

完整链接连同 `#` 后面的密钥会写进 Wave 的本地面板配置。这个面板要像密码一样保管。

## 结束分享

以下情况会结束分享：

- 在普通 TTYBeam 分享里按 `Ctrl-]`；
- 在运行桥接的 Wave 面板里按 `Ctrl-C`；
- 发起分享的进程退出；
- TTL 到期；
- 中继连接或依赖的本地 RPC 断开。

分享结束后，链接不能恢复。分享创建的 Wave 面板会被删除，Wave 原有面板会保留。

## 手机和弱网

手机浏览器直接打开同一条链接。窄屏下有 Esc、Tab、Ctrl-C、方向键、常用符号和输入法面板。

网络短暂中断后，查看端会重连并补一段最近的输出。全屏程序可能无法完整恢复。发起进程退出后，分享不能恢复。

公共中继在中国大陆可能很慢或被阻断。换自托管中继或自定义域名可以换一个入口，没法保证所有网络都能连上。

## 遇到问题

### 链接里没有密钥

完整链接必须带 `#k=...`。聊天软件和文档编辑器有时会把 `#` 后面的内容截掉。

如果刷新后显示缺少密钥，可直接在页面粘贴完整原链接。查看页不会保存这条链接，也不会发给网站服务器。如果链接来自另一个查看页，请在浏览器直接打开原链接。

### 查看端连不上中转服务器

确认发起端和查看端指向同一个中继。自托管查看端还要检查 `site/public/config.js` 里的 `window.TTYBEAM_RELAY`。

### 打开后没有终端

发起进程可能已经退出，TTL 可能已经到期，或者 Wave 工作区里没有其他终端面板可以接入。

### 输入没有反应

这条链接来自 `--read-only` 分享。结束当前分享，重新运行不带 `--read-only` 的命令。

### `attach` 找不到 Wave

请在 Wave 的终端面板里运行 `ttybeam attach`。Wave 会注入 `WAVETERM_JWT`，桥接需要用它连接本地 socket；普通系统终端没有这个环境变量。

## 继续阅读

- [已有终端：Wave](wave.md)
- [安全说明](security.md)
- [自托管](self-hosting.md)
- [常见问题](faq.md)
- [协议 v1](../PROTOCOL.zh-CN.md)
