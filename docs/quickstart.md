# 快速开始

[English](en/quickstart.md) | 简体中文

装好 TTYBeam 后，你可以把正在用的一组终端带进浏览器，也可以带进另一个 Wave 窗口。发起分享的电脑不共享桌面。用浏览器打开链接的设备不用安装 TTYBeam；用 `wave join` 时，那台设备需要 TTYBeam 和 Wave。

最常用的两条命令：

```sh
ttybeam                    # 新建一套终端工作区
ttybeam wave share         # 分享当前 Wave 里的其他终端面板
```

命令会打印一条链接。把链接发到另一台设备，用浏览器打开即可。默认链接可以操作，对方能切换终端、输入命令和新建终端。

## 安装

macOS 和 Linux 可以用 Homebrew：

```sh
brew install tigerroarm/tap/ttybeam
```

找不到 formula 时，先运行 `brew update`，再试一次。

也可以用安装脚本：

```sh
curl -fsSL https://raw.githubusercontent.com/tigerroarm/ttybeam/main/install.sh | sh
```

脚本从最新 GitHub Release 下载对应平台的压缩包，用 `SHA256SUMS` 校验，然后安装到 `~/.local/bin`。如果这个目录不在 `PATH` 里，按脚本最后的提示把它加进去。

从源码构建：

```sh
git clone https://github.com/tigerroarm/ttybeam.git
cd ttybeam
make build
./bin/ttybeam --version
```

需要 Go 1.26.11 或更高版本。原生 Windows 不能作为主机，请使用 WSL。

## 分享一套新终端

运行：

```sh
ttybeam
```

这等于 `ttybeam share`。TTYBeam 会启动一个终端会话，并把它放进新的工作区。浏览器打开链接后，会看到终端标签，可以直接输入。

启动指定命令：

```sh
ttybeam share -- bash -l
ttybeam share -- vim
```

只看不操作：

```sh
ttybeam share --read-only
```

独立模式只管理自己启动的终端。要使用已经开在 Wave 里的终端，用下一节的 Wave 模式。

## 分享 Wave 里的终端

在 Wave 的终端面板里运行：

```sh
ttybeam wave share
```

TTYBeam 会读取当前 Wave 工作区，把其他终端面板加入分享，正在运行这条命令的面板会自动排除。浏览器里每个标签都对应一个真实的 Wave 面板，输入会直接写到那个终端。

默认分享 30 分钟，最长 2 小时：

```sh
ttybeam wave share --ttl 45m
ttybeam wave share --ttl 2h
```

只读分享：

```sh
ttybeam wave share --read-only
```

排除某些面板：

```sh
ttybeam wave share --exclude BLOCK_ID --exclude ANOTHER_BLOCK_ID
```

指定别的 Wave 工作区：

```sh
ttybeam wave share --workspace WORKSPACE_ID
```

默认使用 Wave 注入的 `WAVETERM_WORKSPACEID`。

浏览器里的“新终端”会在 Wave 里创建一个真实终端面板。这次分享创建的面板可以从浏览器关闭，原有 Wave 面板不行。结束分享时，这次创建的面板也会被清理。

Wave 桥接当前按 Wave 0.14.5 实测，使用的是 Wave 内部 RPC，不是公开插件 API。升级 Wave 后可能失效；这时可以先用独立模式。

## 在第二个 Wave 窗口打开

复制发起分享的电脑打印的完整链接，在第二个 Wave 的终端面板里运行：

```sh
ttybeam wave join 'https://ttybeam.pages.dev/t/<room>#k=...&i=...' --split right
```

`--split` 支持 `right`、`down` 和 `tab`。命令会在 Wave 里创建一个 Web 面板，打开同一场分享。

完整链接包含 `#` 后面的密钥，会保存在 Wave 的本地配置里。这个 Web 面板等同于访问凭据，备份或导出 Wave 工作区时要把风险一起考虑。

## 浏览器里的操作

链接打开后：

- 顶部标签用来切换终端；
- 终端本身、键盘和手机底部的快捷键都能发送输入；
- “新终端”在可写分享里创建新的终端；
- 带关闭按钮的标签属于这次分享创建的终端；
- Wave 原有面板没有关闭按钮，避免误删本地会话；
- 右上角可以复制终端中选中的文字。

只读分享可以切换和观看，但没有输入和新终端按钮。

输出可能是提示符、命令回显、日志、令牌或源码。只读分享也会把这些内容显示给拿到链接的人。

## 结束分享

可以这样结束：

- 独立模式下，在发起分享的终端按 `Ctrl-]`；
- Wave 模式下，在发起分享的终端按 `Ctrl-C`；
- 停止 `ttybeam` 进程；
- 等 TTL 到期；
- Wave 本地 RPC 或中继连接断开时，TTYBeam 会结束这场分享。

分享结束后，链接不能恢复。Wave 模式创建的临时终端面板会被清理，原有 Wave 面板保留。

## 手机和弱网

手机浏览器可以直接打开默认链接。窄屏下方有 Esc、Tab、Ctrl-C、方向键和常用符号。中文输入时点“中”，先在本机输入法里完成组合，再点“发送文本”或“发送并回车”。

终端流量比屏幕视频小，但 WSS 仍会受丢包、延迟、代理和 DNS 影响。断线后页面会重连并重新接收最近输出；全屏程序可能只恢复一部分画面，发起分享的进程已经退出时链接不会恢复。

公共中继在中国大陆可能被阻断或变慢。自托管和自定义域名只能改变入口，不能保证大陆网络可达。

## 常见故障

### 链接缺少密钥

完整链接必须包含 `#k=...`。聊天软件和文档编辑器有时会截断 `#` 后面的内容，请重新复制。

### 连接不上中继

检查主机和浏览器站点是否指向同一个中继。自托管时，还要检查 `site/public/config.js` 里的 `window.TTYBEAM_RELAY`。

### 页面能打开，但没有终端

发起分享的进程可能已经退出，TTL 可能已到期，或者 Wave 工作区没有其他终端面板可以分享。独立模式请确认 `ttybeam` 进程仍在运行。

### 不能输入

当前链接来自 `--read-only` 分享。需要输入时，结束当前分享，重新运行不带 `--read-only` 的命令。

### Wave 模式找不到 JWT

请在 Wave 的终端面板里运行命令。`WAVETERM_JWT` 由 Wave 注入，普通系统终端里没有这个环境变量。

### Wave 升级后桥接失效

Wave 模式依赖内部 RPC，当前按 Wave 0.14.5 实测。升级 Wave 后，如果发起分享的一端报 RPC 错误，请先使用独立模式，或更新 TTYBeam。

## 继续阅读

- [Wave 集成](wave.md)
- [安全说明](security.md)
- [自托管](self-hosting.md)
- [常见问题](faq.md)
- [协议 v1](../PROTOCOL.zh-CN.md)
