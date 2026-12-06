# TTYBeam

**The same terminal session, on another device.**

TTYBeam starts a new terminal session, gives you an encrypted link, and lets you open that
same PTY in a browser on another computer or phone. It does not capture your desktop.
Links are read-only by default. `--writable` creates a separate link with input access.

[Website](https://ttybeam.pages.dev) · [中文站点](https://ttybeam.pages.dev/zh/) ·
[Quickstart](docs/quickstart.md) ·
[Security](docs/security.md) · [Self-hosting](docs/self-hosting.md) · [中文](#简体中文)

<p align="center">
  <img src="site/public/brand/og.png" alt="TTYBeam — the same terminal, on another device" width="100%">
</p>

[![CI](https://github.com/tigerroarm/ttybeam/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/tigerroarm/ttybeam/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Wire protocol](https://img.shields.io/badge/wire%20protocol-v1-6fbf8b.svg)](PROTOCOL.md)

## What it does

`ttybeam share` opens a new PTY on the host and prints a link. While the host keeps running,
open that link in a browser on another device and you are in the same terminal session. The
browser page receives terminal frames, decrypts them locally, and renders them with xterm.js.

- A read-only link can only receive terminal output.
- `ttybeam share --writable` creates a second link that can send input. Treat it as shell access.
- A read-only session cannot be upgraded in place. Start a new session with `--writable`.
- The host keeps the process and terminal size. A room supports one host and up to 8 viewers.
- The default TTL is 30 minutes. The maximum is 2 hours.

TTYBeam starts a new PTY. It does not attach to an existing shell, a tmux pane, or a Wave
terminal block.

## Install

Homebrew for macOS and Linux:

```sh
brew install tigerroarm/tap/ttybeam
```

If Homebrew cannot find the formula, run `brew update` and try again.

The install script downloads the latest GitHub Release, verifies the archive against
`SHA256SUMS`, and installs to `~/.local/bin`:

```sh
curl -fsSL https://raw.githubusercontent.com/tigerroarm/ttybeam/main/install.sh | sh
```

Build from source:

```sh
git clone https://github.com/tigerroarm/ttybeam.git
cd ttybeam
make build
./bin/ttybeam --version
```

The current release is `v0.1.0`. Hosts must run macOS or Linux. Windows is supported through
WSL only. The viewer needs a modern browser with WebSocket and WebCrypto support.

## Use

```sh
# Start a new shell and print a read-only link.
ttybeam share

# Start a new shell and print a read-only link plus a writable collaboration link.
ttybeam share --writable

# Run a specific command in the shared PTY.
ttybeam share --ttl 45m --name "deploy debugging" -- bash -l
```

Send the link over a channel you trust. To end the session, press `Ctrl-]` on the host, exit the
shared shell, or wait for the TTL to expire. `Ctrl-C` is sent to the shared shell and does not end
the session.

Useful options:

| Option or variable | Purpose |
| --- | --- |
| `--relay <url>` | Relay WebSocket URL. Overrides `TTYBEAM_RELAY`. |
| `--ttl <duration>` | Session lifetime, for example `30m`, `1800s`, or `45`. Default 30 minutes, maximum 2 hours. |
| `--name <name>` | Name shown in relay presence. |
| `--read-only` | Force a read-only session. This is the default. |
| `--writable` | Create a separate writable collaboration link. High risk. |
| `--no-qr` | Do not print the read-only QR code. |
| `--json` | Print one line of machine-readable JSON to stdout. |
| `TTYBEAM_RELAY` | Default relay WebSocket URL. |
| `TTYBEAM_VIEWER` | Viewer base URL used when generating links. There is no `--viewer` flag. |

## Security

Terminal frames are encrypted between the host and the viewer with AES-256-GCM. HKDF-SHA256
derives separate output and input keys. The relay forwards ciphertext and control messages; it
does not receive the terminal keys.

- The secret is carried in the URL fragment (`#...`). Browsers do not send the fragment in the
  HTTP request. The viewer removes it from the address bar after loading, so a refresh requires
  the original link.
- The relay can still see the room ID, auth hash, host and viewer names, connection times,
  traffic volume, frame counts, and temporary viewer IDs. It can drop frames, delay messages, or
  refuse service.
- The full link is a bearer credential. Anyone with a read-only link can watch; anyone with a
  writable link can type. There are no accounts, roles, or per-viewer revocation. End the whole
  session to revoke access.
- A writable link gives the recipient the same input access as the current shell. It can run
  commands, read files the shell can read, and reach credentials the shell can reach.
- A read-only link still shows everything the terminal prints, including tokens, passwords, and
  private logs.
- A compromised host, browser, browser extension, or link recipient is outside the protocol's
  protection. The project has not had a third-party security audit and has no security SLA.

Read [docs/security.md](docs/security.md) for the threat model and implementation details.

## Relay options

The viewer is a static page. The relay is a Cloudflare Worker with a Durable Object.

**Public relay.** The default `workers.dev` endpoint requires no setup. It has no SLA, and it may
be blocked or slow in mainland China.

**Self-hosted relay.** Deploy the relay and viewer to your own Cloudflare account, then point the
host and viewer page at the same relay URL:

```sh
export TTYBEAM_RELAY="wss://relay.example.com/ws"
export TTYBEAM_VIEWER="https://viewer.example.com"
ttybeam share
```

The viewer also needs `window.TTYBEAM_RELAY` in `site/public/config.js` set to the same relay.
See [docs/self-hosting.md](docs/self-hosting.md).

**Private network / Tailscale.** You can run the relay on a machine reachable over Tailscale, or
put it behind Cloudflare Tunnel or a private reverse proxy. Use a trusted TLS endpoint and point
both the host and viewer page at it. Tailscale is a deployment option today; there is no built-in
Tailscale switch. See the
[Tailscale setup](docs/self-hosting.md#51-通过-tailscale-访问私有-relay).

The public relay is best for quick sessions and low traffic. It does not provide a mainland China
availability guarantee, and a custom domain or self-hosted relay does not create one.

## Limits

- One host and at most 8 viewers per room.
- Default TTL 30 minutes, maximum 2 hours. The TTL cannot be extended.
- The host owns the PTY size. Viewers cannot resize it.
- TUI and alternate-screen apps may not recover fully after a reconnect. TTYBeam replays raw PTY
  bytes; it does not restore application-private state.
- No accounts, roles, command approval, audit trail, or per-viewer removal.
- No persistent terminal session. When the host exits, the room closes.
- Native Windows is not supported. Use WSL.
- TTYBeam is an independent project. It is not a Wave Terminal plugin and is not affiliated with
  Wave.

## Documentation

| Document | Contents |
| --- | --- |
| [Quickstart](docs/quickstart.md) | Install, first share, phone use, weak networks, troubleshooting |
| [Security](docs/security.md) | Key flow, URL fragments, relay metadata, writable-link risk, threat model |
| [Self-hosting](docs/self-hosting.md) | Cloudflare Workers/DO relay, viewer deployment, custom domains |
| [FAQ](docs/faq.md) | Common questions and limits |
| [Wave Terminal](docs/wave.md) | Design inspiration and why TTYBeam cannot attach to an existing Wave block |
| [Protocol](PROTOCOL.md) | v1 wire protocol, room rules, encrypted frames, reconnect behavior |

Report vulnerabilities privately through
[GitHub Security Advisories](https://github.com/tigerroarm/ttybeam/security/advisories/new).

## Development

The CLI uses Go 1.26.11 or newer. The site and relay use Node.js 22; the relay requires Node.js
22.12 or newer.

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

Real PTY behavior still needs a browser and relay end-to-end test. Unit tests do not replace that.

## Wave Terminal

TTYBeam's handling of blocks, PTYs, RPC, and terminal events was inspired by
[Wave Terminal](https://github.com/wavetermdev/waveterm). TTYBeam is an independent open-source
project. It is not an official Wave plugin, and the Wave team does not endorse it. See
[docs/wave.md](docs/wave.md).

## License

[Apache-2.0](LICENSE)

---

## 简体中文

TTYBeam 做一件事：新开一个终端会话，生成一条带密钥的链接。发起分享的电脑保持运行时，你可以在
另一台电脑或手机上用浏览器打开同一个 PTY。它不采集桌面画面。

- 默认只读。只读链接只能看。需要输入时，重新运行 `ttybeam share --writable`，生成新的协作
  链接；这条链接等同于把当前 shell 的输入权限交给对方。
- 终端帧使用 AES-256-GCM 加密，输出和输入密钥由 HKDF-SHA256 分开派生。密钥放在 URL 的
  `#` 片段里，relay 不会收到；relay 仍能看到房间、连接时间、流量和 auth 等元数据。
- 可以自托管 relay，也可以把它放到 Tailscale 可达的私有网络里。Tailscale 是部署方式，
  目前没有内置开关。步骤见
  [Tailscale 部署说明](docs/self-hosting.md#51-通过-tailscale-访问私有-relay)。
- 公共 relay 没有 SLA，`workers.dev` 在中国大陆可能被阻断或很慢。
- 只分享新开的 PTY，不能接入已有 shell、tmux pane 或 Wave terminal block。
- 项目没有第三方安全审计，也没有安全 SLA。发起分享的电脑、浏览器或链接接收者被攻破时，
  会话仍可能泄露。

安装：

```sh
brew install tigerroarm/tap/ttybeam
```

开始一个只读会话：

```sh
ttybeam share
```

需要远端输入时：

```sh
ttybeam share --writable
```

把链接发给确实需要访问的人。结束后在发起分享的电脑上按 `Ctrl-]`，或者退出被分享的 shell。

更多说明：

- [快速开始](docs/quickstart.md)
- [安全说明](docs/security.md)
- [自托管](docs/self-hosting.md)
- [常见问题](docs/faq.md)
- [TTYBeam 与 Wave Terminal](docs/wave.md)
