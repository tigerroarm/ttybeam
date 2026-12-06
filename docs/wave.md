# TTYBeam 与 Wave Terminal

## 感谢 Wave

TTYBeam 的设计受到 [Wave Terminal](https://github.com/wavetermdev/waveterm) 启发，尤其是它对
block、PTY、RPC 和终端事件的拆分，以及把数据面做窄、把权限和生命周期讲清楚的工程取舍。
感谢 Wave Terminal 团队和 `wavetermdev/waveterm` 的贡献者。

这里借鉴的是交互和架构思路，不是宣称复制了 Wave 的界面，也不代表 Wave 团队参与、审核或
背书了 TTYBeam。

## 当前是什么关系

- TTYBeam 是一个**独立项目**，不是 Wave Terminal 官方功能。
- 当前**不是 Wave 原生插件**，没有安装在 Wave 里、没有接入 Wave 的正式插件 API，也没有
  在 Wave 的 block 上增加“分享此终端”按钮。
- 从产品形态上，它可以被看作一个独立复刻和未来的插件候选：先验证“把新 PTY 安全递给浏览器”
  这件事，再讨论是否值得做原生集成。
- Wave 本体的问题应反馈给 Wave；TTYBeam 的协议、relay、viewer 和 CLI 问题反馈给本项目。

## 今天能做到什么

你可以在 Wave 的某个 terminal block 里运行：

```sh
ttybeam share
```

TTYBeam 会**在这个 block 里启动一个新的 shell/PTY**，并分享这个新会话。它也可以运行指定命令：

```sh
ttybeam share -- bash -l
ttybeam share --writable -- vim
```

但这不等于接管了 Wave block 本身。实际边界是：

- 不会读取 Wave block 已有的 scrollback；
- 不会挂接该 block 已经运行的 shell 或进程；
- 不会把协作输入直接注入 Wave 的 terminal block；
- 不会同步 Wave 的其他 block、编辑器内容或桌面窗口；
- 关闭 TTYBeam 会话不会自动关闭或管理原来的 Wave block。

换句话说，Wave block 只是启动 `ttybeam` 的地方；被分享的是 TTYBeam 自己新开的 PTY。

## 为什么不能直接接管已有 terminal block

一个原生“分享此 block”功能需要的不只是一个按钮，还至少需要：

- 枚举并稳定标识目标 terminal block；
- 获取该 block 背后的 terminal/PTY 数据流和生命周期状态；
- 在明确的权限边界下订阅输出、写入输入；
- 处理尺寸变化、退出、重连、scrollback 和应用层状态；
- 决定这些能力是否允许第三方插件访问，以及如何授权和撤销。

这些能力属于终端宿主，而不是一个外部 CLI 能可靠推断出来的东西。当前 TTYBeam 没有这些
接口，也不会假装通过截屏、模拟按键或读取不稳定的 UI 状态去“接管”一个 block。这样做既不
可靠，也会让权限边界变得不清楚。

未来若做原生集成，需要 Wave 核心提供并明确承诺合适的 terminal/PTY 接口、生命周期回调、
权限模型和插件授权机制。仅有前端展示能力或非稳定 RPC 通常不够。当前不能断言这些接口
已经存在，也没有可以依赖的集成时间表。

## 可能的集成方向（未承诺实施）

如果未来 Wave 核心愿意提供稳定接口，比较合理的候选方向是：

1. **只分享 TTYBeam 新开的 block**：插件明确创建一个新的终端会话，而不是碰现有 block。
2. **显式选择并分享一个 block**：只有用户手动选择、确认权限和链接模式后，才通过核心 API
   建立分享通道。
3. **把 viewer 权限映射到 Wave 的会话**：明确只读/可写、谁能加入、何时撤销，并让 host 在
   Wave UI 里看到正在观看和可输入的状态。

这些只是设计方向，不是路线图承诺。没有 Wave 核心接口和双方共同定义的权限边界，不建议
对外宣称“支持 Wave 原生分享”。

## 今天的推荐用法

```sh
# 在 Wave 的 terminal block 里运行
ttybeam share

# 需要对方操作时，明确开新会话
ttybeam share --writable
```

把 TTYBeam 当成 Wave 旁边的一条窄通道：它解决一次临时的终端查看或接管，不试图替代 Wave
的 block 管理、布局、文件浏览或 agent 工作流。

## 相关链接

- [Wave Terminal 源码](https://github.com/wavetermdev/waveterm)
- [TTYBeam 快速开始](quickstart.md)
- [TTYBeam 安全说明](security.md)
- [TTYBeam FAQ](faq.md)
