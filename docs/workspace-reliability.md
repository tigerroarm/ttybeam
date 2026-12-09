# 工作区可靠性与性能复验

[English](en/workspace-reliability.md) | 简体中文

修改查看端的重连或输出逻辑前，先跑 `scripts/benchmark-workspace.mjs`。它会启动真实 Go CLI 和 PTY、在本地 Workers 运行时启动中继，再用 Chromium 打开构建好的页面。所有流量均走本机回环地址，测试端只运行临时脚本，不接触生产部署、Wave 凭证或用户的终端。

## 改动

- **连接：** 连上中继不等于工作区可用。收到并验证主机发来的工作区后，查看端才显示「已连接」，并打开有权限的操作。中继和工作区握手各有超时。短暂断线时先快速重试一次，反复失败才拉长间隔。原选中的终端如果仍存在，重连后会继续显示它。
- **输出：** 小块输出合并后交给 xterm，达到排队上限时才等待渲染。完成回放前会等待最后一批输出。这样不必每次写入都等回调，同时保留输出顺序、V1 协议和中继路由。这里限制的是浏览器交给 xterm 的排队数据，不是对整条 WebSocket 链路实现端到端限流。
- **第一次打开：** CLI 区分可操作链接和只读链接，注明二维码的权限。刷新会丢弃密钥；这时可以在同源查看页粘贴完整的原链接。页面不保存这些内容，也不会把密钥放进 HTTP 请求。只读工作区不会因收到单终端元数据而开放输入。
- **参考实现：** [xterm.js 流量控制](https://xtermjs.org/docs/guides/flowcontrol/)解释了逐块等待回调的开销；[ttyd](https://github.com/tsl0922/ttyd)可作浏览器入口的参考，[GoTTY](https://github.com/yudai/gotty)可作重连策略的参考。TTYBeam 保留自己的中继、工作区和端到端加密语义，下表没有竞品性能结论。

## 本地实测

每个版本在同一台 Linux 云电脑上运行三轮；每轮测五次输入回显、五次断线恢复，再取三轮结果的中位数。使用无头 Chromium 158，浏览器、Worker 和 PTY 均在本地。连续输出使用 639,000 字节的合成内容，不含 PTY 转换换行时增加的字节。

| 场景 | 原版（`1bff8bd`） | 候选版 |
| --- | ---: | ---: |
| 打开页面到看到第一个标记 | 213 ms | 264 ms |
| 输入一行到看到回显 | 62 ms | 55 ms |
| 看到批量输出的最后一个标记 | 871 ms | 183 ms |
| 断线到看到回放结束 | 3,325 ms | 402 ms |

首屏样本有波动，这次没有证明首屏加快。重连数据来自主动断开查看端后重新连接，期间主机保持在线，不能外推到主机退出、广域网拥堵或任意全屏程序的恢复。另外，iPhone 结果来自 Chromium 的设备模拟，原生 Safari、Firefox、Edge 和 Wave 桌面要独立验证。

## 复现

按 README 准备 Go 和 Node；接着安装 Playwright 和 Chromium：

```sh
make build
(cd site && npm ci && npm run build)
(cd relay && npm ci)
pw_tmp="$(mktemp -d)"
npm install --prefix "$pw_tmp" --no-save playwright@1.65.2
"$pw_tmp/node_modules/.bin/playwright" install chromium
TTYBEAM_PLAYWRIGHT="$pw_tmp/node_modules/playwright/index.mjs" \
  TTYBEAM_REQUIRE_PASTE=1 node scripts/benchmark-workspace.mjs
```

如果用已安装的 Chromium，可以指定 `CHROMIUM_EXECUTABLE`。复测旧版时设 `TTYBEAM_REQUIRE_PASTE=0`，跳过旧版不支持的粘贴恢复等检查。不要公开测试链接、浏览器录制，或从真实会话采集的终端内容。

安装所需的 Playwright 浏览器后，可用 `TTYBEAM_BROWSER=chromium|firefox|webkit` 指定运行引擎。设置 `TTYBEAM_LINK_PROFILE=weak` 会给查看端与中继之间的连接增加 60 毫秒单向延迟，并将每个方向限制为 512 KiB/s。这是受控模拟，不代表真实公网，也没有模拟丢包。CI 分别验证三个引擎的正常网况，以及 Chromium 的限速网况。
