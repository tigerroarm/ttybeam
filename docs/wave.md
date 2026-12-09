# 接入已有终端：Wave

[English](en/wave.md) | 简体中文

TTYBeam 平时会自己启动 Bash、Zsh、Fish 或其他命令。这一页只讲可选适配：接入 Wave Terminal 0.14.5 里已经开着的终端面板。

## 接入当前工作区

在 Wave 的终端面板里运行：

```sh
ttybeam attach
```

TTYBeam 会读取当前 Wave 工作区，把其他终端面板接进来，并排除运行桥接命令的这个面板。链接打印出来后，用浏览器打开。

`ttybeam wave share` 是同一个命令的兼容别名。

分享默认可写。浏览器可以：

- 切换 Wave 里的各个终端面板；
- 往当前面板输入命令；
- 点“新终端”，在 Wave 中创建真实终端面板；
- 关闭这次分享创建的面板。

Wave 原有面板没有关闭按钮。它们由 Wave 管理，浏览器只负责显示和输入。

只读分享：

```sh
ttybeam attach --read-only
```

只读链接可以切换并观看所有面板，不能输入、新建或关闭终端。

选择工作区或排除面板：

```sh
ttybeam attach --workspace WORKSPACE_ID
ttybeam attach --exclude BLOCK_ID --exclude ANOTHER_BLOCK_ID
```

`--workspace` 默认取 `WAVETERM_WORKSPACEID`。

## 在浏览器里新建终端

浏览器里的“新终端”按钮会调用 Wave 的本地 RPC，在当前标签里创建终端面板并启动 shell。新面板会像 Wave 自己创建的终端一样出现在布局里。

这次分享创建的面板带 `closable` 标记。查看端关闭它或分享结束时，TTYBeam 会请求 Wave 删除这些面板。原有面板没有这个标记，即使伪造关闭请求，主机也会拒绝。

## 在第二个 Wave 窗口打开

复制发起端打印的完整链接，在另一台电脑的 Wave 终端里运行：

```sh
ttybeam wave join 'https://ttybeam.pages.dev/t/<room>#k=...&i=...' --split right
```

`--split` 支持 `right`、`down` 和 `tab`。命令会创建 Wave Web 面板，连到同一个房间。两个 Wave 窗口和普通浏览器看到的是同一组终端。

完整链接会写进 Wave 的本地面板配置。`#k` 和 `#i` 分别是输出密钥和输入密钥。这个面板，以及导出的 Wave 工作区配置，都要像密码一样保管。

`wave join` 打开的是 TTYBeam 查看端，不会复制源 Wave 的布局。窗口和面板布局仍由第二个 Wave 管理。

## Wave RPC 和版本

Wave 会给它启动的终端进程注入 `WAVETERM_JWT`。TTYBeam 用这个值连接本地 Wave socket，完成这些操作：

- 列出当前工作区的面板；
- 订阅终端输出；
- 发送输入和尺寸调整；
- 创建、删除本次分享创建的面板；
- 创建 `wave join` 使用的 Web 面板。

当前按 Wave 0.14.5 实测。桥接使用 Wave 内部 RPC，不是公开插件 API；Wave 升级后可能改变接口，导致接入失败。

可写分享拿到的是真实 Wave shell。这个 shell 可以打印 `WAVETERM_JWT` 和其他环境变量。TTYBeam 不把 JWT 放进中继流量，但拿到 shell 的人可以在本机终端里读到它。风险说明见 [安全文档](security.md)。

其他终端软件里已经在运行的 shell，如果软件没有提供本地终端接口，TTYBeam 接不进来。可以用 `ttybeam` 或 `ttybeam share` 新开一个共享 shell。

## 和新建终端工作区的区别

| 项目 | `ttybeam` / `ttybeam share` | `ttybeam attach` |
| --- | --- | --- |
| 终端来源 | TTYBeam 新建的 PTY | Wave 0.14.5 里已经开着的面板 |
| shell 选择 | `$SHELL`、`--shell` 或命令 | 每个 Wave 面板原来的 shell |
| 浏览器新建终端 | 主机上的新 PTY | Wave 里的新面板 |
| 浏览器关闭终端 | 可以关闭查看端新建的终端 | 可以关闭分享创建的 Wave 面板 |
| 是否依赖 Wave | 不依赖 | 依赖，而且要在 Wave 里运行 |
| 兼容范围 | TTYBeam 和主机终端 | 还依赖 Wave 的内部 RPC |

## 遇到问题

### 运行 `attach` 的面板没被分享

这个面板正在承载桥接进程，分享它会形成回环。要分享这个面板，请在另一个 Wave 终端里启动分享。

### 找不到 `WAVETERM_JWT`

请在 Wave 的终端面板里运行 `ttybeam attach`。普通系统终端没有这个环境变量。

### Wave 升级后桥接失效

适配器按 Wave 0.14.5 实测，内部 RPC 变化后可能失效。可以先改用 `ttybeam` 新开终端，等适配器更新。

### 查看端认证失败

使用完整链接，包括 `#k=...&i=...`。`wave join` 创建的 Wave Web 面板也要保留完整 URL。

## 项目关系

TTYBeam 是独立项目。Wave 团队没有参与开发，也没有为它背书。
