# 快速开始

> 共享终端，不共享屏幕。<br>
> Share the terminal, not the screen.

安装完成后，TTYBeam 的核心流程很短：运行 `ttybeam share`，把链接递给对方，对方在浏览器里打开。
默认只读；要允许远端输入，必须另外生成协作链接。

## 1. 准备环境

- host 支持 macOS 和 Linux；Windows 原生环境不支持，请使用 WSL。
- host 需要能访问 relay 的 WebSocket 地址，通常是出站 TCP 443/WSS。不需要在 host 上开放入站端口。
- viewer 是浏览器页面，使用时需要现代浏览器，并支持 WebSocket 和 WebCrypto。
- 双方都要能访问对应站点和 relay。公司代理、DNS、企业 TLS 检查可能拦截其中的一部分。

## 2. 安装

### Homebrew

官网当前主推：

```sh
brew install tigerroarm/tap/ttybeam
```

Tap 和对应版本是否已经发布，请以仓库、Tap 和 Releases 的当前状态为准。如果命令提示找不到
formula，使用下面的 Release 脚本或源码构建，不要把安装问题当成 CLI 问题。

验证：

```sh
ttybeam --version
```

预期输出类似：

```text
TTYBeam 0.1.0
```

### curl 安装脚本

```sh
curl -fsSL https://raw.githubusercontent.com/tigerroarm/ttybeam/main/install.sh | sh
```

脚本会：

1. 从 `tigerroarm/ttybeam` 的 latest GitHub Release 解析版本；
2. 下载当前 `darwin`/`linux` 与 `amd64`/`arm64` 对应的压缩包；
3. 下载 `SHA256SUMS` 并校验归档；
4. 安装到 `${HOME}/.local/bin/ttybeam`。

这条路径要求 `v0.1.0` 或 `latest` Release 已经有可下载资产。仓库中的 CLI 版本是 `0.1.0`，
但文档不保证此刻发布已经完成；如果脚本报“无法确定最新版本”或下载 404，请等 Release 发布
后再试，或直接源码构建。

需要固定版本时，可以先下载脚本再执行，避免把版本变量只传给 `curl`：

```sh
curl -fsSL https://raw.githubusercontent.com/tigerroarm/ttybeam/main/install.sh -o /tmp/ttybeam-install.sh
TTYBEAM_VERSION=0.1.0 sh /tmp/ttybeam-install.sh
```

如果 `ttybeam` 不在 `PATH` 中，脚本会提示：

```sh
export PATH="$HOME/.local/bin:$PATH"
```

也可以通过 `TTYBEAM_INSTALL_DIR` 改变安装目录。

### 源码构建

需要 Go 1.26.11 或更高版本：

```sh
git clone https://github.com/tigerroarm/ttybeam.git
cd ttybeam
make build
./bin/ttybeam --version
```

## 3. 开一个只读会话

```sh
ttybeam share
```

TTYBeam 会先连接 relay，再启动一个新的 `$SHELL`。终端里会显示：

- 房间 ID；
- 只读链接；
- 会话名称、relay 和 TTL；
- 当前 viewer 数和输入模式；
- 只读二维码（使用终端时会尝试显示）。

把链接或二维码交给对方。对方在浏览器里打开后即可看到这个新 PTY 的输出。

**二维码只承载只读链接。** 即使 host 使用 `--writable`，二维码仍然只指向只读入口。需要手机
协作时，请复制终端打印的完整协作链接，不要在二维码旁误导对方。

结束方式：

- host 按本地 `Ctrl-]`（`Ctrl-C` 会正常转发给被分享的 shell）；
- 退出被分享的 shell/命令；
- TTL 到期；
- host 或 relay 连接异常，导致会话结束。

结束后房间失效，host 不再使用该会话密钥并释放回放缓冲。Go 运行时和操作系统不保证内存
立即擦除，因此这里不作“已可靠 zeroize”的承诺。

## 4. 需要远端输入时

```sh
ttybeam share --writable
```

这会额外生成 `in_secret` 和协作链接。协作链接等同于把当前 shell 的输入权限交给对方：

- 对方可以在该 shell 权限范围内执行命令；
- 能读的文件、环境变量和凭据，协作方通常也能触达；
- 可写链接没有更细的角色或命令白名单；
- 只发给信任的人，不要贴到公开 issue、群聊或日志里。

只读会话不能临时“升级”为可写。需要输入时，请结束当前会话并重新运行带 `--writable` 的命令。

## 5. 运行指定命令

默认启动 `$SHELL`。也可以把命令放在 `--` 后面，TTYBeam 会把这个命令作为新 PTY 的主进程：

```sh
# 启动登录 shell
ttybeam share -- bash -l

# 运行一条命令；这里由 bash 解析管道和变量
ttybeam share -- bash -lc 'npm test 2>&1 | tee /tmp/test.log'

# 分享一个 TUI
ttybeam share --writable --ttl 1h -- vim
```

`--` 之后的参数按原样传给目标命令，不经过 TTYBeam 自己的 shell 解析。需要 shell 语法时，
显式调用 `bash -lc` 或 `sh -c`。

## 6. 常用参数

```text
ttybeam share [flags] [--] [命令 [参数...]]
ttybeam host  [flags] [--] [命令 [参数...]]   # share 的别名
```

| 参数/环境变量 | 作用 |
| --- | --- |
| `--relay <url>` | relay WebSocket 地址；覆盖 `TTYBEAM_RELAY` |
| `--ttl <时长>` | 会话有效期，例如 `30m`、`1800s`、`45s`；纯数字按秒解析；默认 30 分钟，最大 2 小时 |
| `--name <名称>` | relay presence 中显示的主机名称 |
| `--read-only` | 强制只读；默认行为 |
| `--writable` | 生成独立的可写协作链接；高风险 |
| `--no-qr` | 不显示只读二维码 |
| `--json` | 向 stdout 输出单行机器可读 JSON |
| `TTYBEAM_RELAY` | 默认 relay 地址 |
| `TTYBEAM_VIEWER` | 生成链接时使用的 viewer 站点基址 |

当前没有 `--viewer` 参数。请通过环境变量切换 viewer：

```sh
TTYBEAM_VIEWER=https://viewer.example.com ttybeam share
```

`--relay` 可以选择自己的 relay：

```sh
ttybeam share --relay wss://relay.example.com/ws
```

但 viewer 页面也必须配置同一个 relay。修改 viewer 的 `config.js` 后重新构建，具体见
[self-hosting.md](self-hosting.md)。

## 7. 在手机和弱网环境使用

### 手机

1. 在 host 终端里生成只读链接或二维码；
2. 用手机浏览器打开，先确认能正常显示；
3. 如果确实需要输入，单独发送可写协作链接；
4. 在窄屏下使用底部的 Esc、Tab、Ctrl-C、方向键和常用符号；
5. 中文输入建议点“中”按钮，先在本地输入法里完成组合，再点“发送文本”或“发送并回车”。

移动端体验仍受浏览器、输入法、屏幕宽度和目标程序控制。终端尺寸由 host 决定，手机不会修改
host 的 PTY 大小；行很宽时可能需要横向滚动，TUI 也可能不适合手机。

### 弱网

终端字节流通常比屏幕视频占用更少，但这不保证 2G、酒店 Wi-Fi 或跨境链路一定可用。
viewer 断线后会按退避间隔尝试重连；重连时 host 会重新发送 `meta` 和最近 2 MiB 的 PTY 回放。

- 网络抖动后能恢复多少画面，取决于断线期间丢失的字节和终端程序本身；
- 全屏/TUI 应用可能只恢复部分画面；
- host 退出后，viewer 重连不会把会话救回来；
- 手机浏览器切到后台后可能被系统暂停，回到前台时请触发重试；
- 公司代理、DNS、TLS 检查和 WebSocket 策略仍可能阻断连接。

### 中国大陆

不承诺稳定可用。`workers.dev` 在中国大陆可能无法解析、TLS 握手被干扰，或受到运营商、企业
网络和跨境链路影响。自托管或自定义域名只能减少对公共 `workers.dev` 域名的依赖，不等于
大陆可达；请在目标城市、运营商、移动网络和公司网络里实测。TTYBeam 没有中国大陆 SLA。

## 8. 常见问题排查

### `brew install` 找不到 formula

Tap 可能尚未发布或尚未同步。改用 Release 安装脚本或源码构建。

### curl 脚本失败

检查是否已有 `v0.1.0` 或 `latest` Release，以及对应平台归档和 `SHA256SUMS`。Release 尚未
发布时，脚本无法凭空下载二进制。

### `连接 relay 失败`

- 确认 host 能访问 relay 的 WSS 地址；
- 检查 `TTYBEAM_RELAY` 和 `--relay` 是否写错；
- 用 `curl -fsS https://<relay-host>/healthz` 检查 relay 健康状态；
- 检查公司代理、TLS 证书、DNS 和防火墙；
- 自托管时确认 viewer 的 `config.js` 指向同一个 relay。

### viewer 提示链接缺少密钥

分享链接必须包含 `#k=...` 片段。聊天软件、文档编辑器或二维码工具可能截断 `#` 后面的内容，
请重新复制完整链接。

### viewer 提示 room not found

host 可能已经退出、TTL 已到期，或链接来自另一场会话。重新运行 `ttybeam share`。

### viewer 能看但不能输入

默认只读链接本来就没有输入能力。需要输入时重新开一个带 `--writable` 的会话，并发送协作链接。

### TUI 重连后画面异常

这是已知边界。回放的是原始 PTY 字节，不包含任意全屏应用的完整内部状态。重开程序或新会话
通常比反复重连更可靠。

## 下一步

- [安全说明](security.md)
- [自托管](self-hosting.md)
- [FAQ](faq.md)
- [TTYBeam 与 Wave Terminal](wave.md)
- [Wire Protocol v1](../PROTOCOL.md)
