# TTYBeam 与 Wave Terminal

[English](en/wave.md) | 简体中文

TTYBeam 可以直接使用当前 Wave 工作区里已有的终端面板，不需要另开一套空白终端。你在一个面板里运行命令，浏览器和另一个 Wave 窗口就能看到同一组面板，并继续输入。

也可以不用 Wave，运行 `ttybeam` 新建一套独立的终端工作区。两种模式的差别放在本文最后。

## 发起分享

在 Wave 的任意终端面板里运行：

```sh
ttybeam wave share
```

命令会读取当前 Wave 工作区，列出其他终端面板，并排除正在运行 `ttybeam wave share` 的这个面板。链接打印出来后，用浏览器打开即可。

分享默认可写。浏览器可以：

- 切换 Wave 里的各个终端面板；
- 往当前面板输入命令；
- 点“新终端”，在 Wave 中创建一个真实终端面板；
- 关闭这次分享创建的面板。

已有的 Wave 面板没有关闭按钮。它们的生命周期仍由 Wave 管理，浏览器只负责显示和输入。

只读模式：

```sh
ttybeam wave share --read-only
```

只读链接仍能切换并观看所有面板，但不能输入、新建或关闭终端。

需要限制分享范围时，可以排除某些面板：

```sh
ttybeam wave share --exclude BLOCK_ID --exclude ANOTHER_BLOCK_ID
```

指定其他工作区：

```sh
ttybeam wave share --workspace WORKSPACE_ID
```

默认使用 Wave 注入的 `WAVETERM_WORKSPACEID`。

## 新终端和关闭权限

浏览器里的“新终端”会调用 Wave 的本地 RPC，在当前标签页里创建终端面板，再启动对应的终端进程。这个面板会像 Wave 自己创建的终端一样出现在界面里。

分享创建的面板带 `closable` 标记。浏览器点关闭时，TTYBeam 调用 Wave 删除这个面板。分享结束时，这类面板也会被清理。

原有 Wave 面板不带 `closable` 标记。即使有人伪造关闭请求，主机也会拒绝。要关闭它们，仍需在 Wave 里操作。

## 在第二个 Wave 窗口打开

在第二个 Wave 的终端面板里运行：

```sh
ttybeam wave join 'https://ttybeam.pages.dev/t/<room>#k=...&i=...' --split right
```

TTYBeam 会在当前标签页里创建一个 Web 面板，用完整分享链接打开页面。`--split` 支持：

```text
right   在右侧拆分（默认）
down    在下方拆分
tab     不拆分，放在当前布局里
```

完整链接会写进 Wave 的本地面板配置。`#k` 和 `#i` 是解密和输入的密钥，因此这个 Web 面板本身就是凭据。把 Wave 工作区备份、导出或发给别人时，要连同这些面板一起考虑风险。

`wave join` 只是在 Wave 里打开一个普通 Web 面板；真正显示终端的是浏览器页面。
要用这条命令，接收端的电脑需要已经装好 Wave 和 TTYBeam。只用浏览器接收时，接收端不需要安装 TTYBeam，也不需要 Wave。

## Wave 本地 RPC 和版本

Wave 会给它启动的终端进程注入 `WAVETERM_JWT`。TTYBeam 使用这个 JWT 连接本机 Wave socket，调用以下能力：

- 列出当前工作区的面板；
- 读取终端快照；
- 订阅终端输出；
- 向终端写入输入；
- 创建和删除分享自己创建的面板；
- 读取标签名称；
- 在 `wave join` 中创建 Web 面板。

当前实现已在 Wave 0.14.5 上实测。它使用的是 Wave 内部 RPC，不是公开插件 API，也没有稳定兼容承诺。Wave 修改命令名、字段或权限模型后，桥接可能失效。

JWT 只用于本机 WebSocket。TTYBeam 不会把它放进中继消息或页面脚本。可写分享仍能在 Wave 终端里读取环境变量，所以对方可能看到这个 JWT；这与把终端交给对方操作是同一层风险。详见 [安全说明](security.md)。

## 与独立模式的区别

| 项目 | `ttybeam` / `ttybeam share` | `ttybeam wave share` |
| --- | --- | --- |
| 终端来源 | TTYBeam 自己启动的终端 | 当前 Wave 工作区已有的终端面板 |
| 浏览器能输入 | 默认可以 | 默认可以 |
| 浏览器新建终端 | 新建 TTYBeam 终端 | 在 Wave 里新建真实终端面板 |
| 原有终端能否从浏览器关闭 | 初始终端不能，浏览器新建的可以 | Wave 原有面板不能，分享新建的可以 |
| 是否需要 Wave | 不需要 | 需要，并在 Wave 终端面板内运行 |
| 稳定性 | 只依赖 TTYBeam 和本地终端 | 另受 Wave 本地 RPC 版本影响 |

## 常见问题

### 当前面板为什么没有出现在页面里？

`ttybeam wave share` 会自动排除运行桥接命令的面板。它需要保持运行，不能把自己的输出再分享给自己。要使用这个面板里的终端，请在另一个 Wave 终端面板里启动分享。

### 浏览器里没有“新终端”按钮

检查链接是否来自 `--read-only` 分享，以及发起分享的进程是否仍在运行。只读链接不能改动工作区。

### Wave 中的面板存在，但浏览器没有输出

先确认发起分享的进程还在，再检查 Wave 版本是否仍是 0.14.5 附近。桥接连接断开时，TTYBeam 会结束整个分享，避免留下只能看旧画面的页面。

### 两个 Wave 窗口看到的是同一组终端吗？

是。`wave join` 打开的 Web 面板连接同一个房间和同一组密钥。两边看到的输出、输入和新建终端都会同步到源 Wave 工作区。

## 致谢

TTYBeam 的 Wave 集成参考了 [Wave Terminal](https://github.com/wavetermdev/waveterm) 的面板、终端和 RPC 设计。TTYBeam 是独立项目，Wave 团队没有参与开发，也没有为它背书。
