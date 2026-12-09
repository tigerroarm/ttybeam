# TTYBeam

English | [简体中文](README.zh-CN.md)

**Your terminal workspace, anywhere.**

TTYBeam opens the same terminal workspace in a browser or a second Wave window. Switch panes, type commands, create terminals, or close terminals that the share created. The live shells stay on the source machine; your desktop is never streamed.

```sh
# Start a new TTYBeam terminal workspace
ttybeam

# Share the terminal panes already open in Wave
ttybeam wave share
```

The command prints one link. Open it on another device, or open the same link inside another Wave window. Both windows stay on the same live terminal sessions. The host process must stay running; stop it or let the share expire, and the link stops working.

<p align="center">
  <img src="site/public/brand/og.png" alt="TTYBeam terminal workspace in a browser" width="100%">
</p>

[![CI](https://github.com/tigerroarm/ttybeam/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/tigerroarm/ttybeam/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Wire protocol](https://img.shields.io/badge/wire%20protocol-v1-6fbf8b.svg)](PROTOCOL.md)

## Two ways to use it

### Standalone

`ttybeam` creates a terminal workspace owned by TTYBeam. It starts with one shell, and a writable browser session can add more terminals.

```sh
ttybeam
ttybeam share                 # same thing
ttybeam share -- bash -l      # start a specific command
ttybeam share --read-only     # watch only
```

Standalone mode manages only the shells it starts. Use Wave mode for terminals that are already open in Wave.

### Wave

Run this inside a Wave terminal pane:

```sh
ttybeam wave share
```

TTYBeam shares the other terminal panes in the current Wave workspace. It leaves out the pane running the bridge, so the command does not share its own terminal. The browser can switch between the real Wave panes and type into them.

Clicking **New terminal** creates a real terminal pane in Wave. The browser can close panes created by that share. It cannot delete the Wave panes that were already there.

To open the same share inside another Wave window:

```sh
ttybeam wave join 'https://ttybeam.pages.dev/t/<room>#k=...&i=...' --split right
```

`--split` accepts `right`, `down`, or `tab`. The full URL is stored in the local Wave block configuration, including the part after `#`. Treat that Wave block as a credential.

Wave mode uses Wave's local RPC socket through the `WAVETERM_JWT` that Wave provides to its terminal processes. It was tested with Wave 0.14.5 and is tied to the RPC shape of that version. It is not a public Wave plugin API and may break when Wave changes.

## Install

Homebrew:

```sh
brew install tigerroarm/tap/ttybeam
```

Install script:

```sh
curl -fsSL https://raw.githubusercontent.com/tigerroarm/ttybeam/main/install.sh | sh
```

The script downloads the latest GitHub Release, checks the archive against `SHA256SUMS`, and installs to `~/.local/bin`.
It follows your shell locale. Set `TTYBEAM_LANG=en` or `TTYBEAM_LANG=zh` to choose the installer language.

From source:

```sh
git clone https://github.com/tigerroarm/ttybeam.git
cd ttybeam
make build
./bin/ttybeam --version
```

TTYBeam runs on macOS, Linux, and Windows through WSL. The browser needs WebSocket and WebCrypto support.

## Web viewer

One link opens one workspace. Every terminal appears as a tab. With a writable link you can type, switch terminals, create terminals, and close terminals that carry a close button. With `--read-only`, you can watch and switch tabs but cannot send input or change the workspace.

A browser receiver does not install anything. `wave join` runs inside Wave, so that device needs both Wave and the TTYBeam binary. Send the link through a trusted channel and keep it out of public issues, screenshots, and logs.

## Security

A writable link is remote shell access. Anyone with it can act as the host user in every shared terminal: run commands, read files, use credentials available to that user, and change anything that user can change.

Terminal frames are encrypted between the host and viewer with AES-256-GCM. HKDF-SHA256 derives separate output and input keys from the secrets in the URL fragment. The relay forwards ciphertext and connection metadata, but it does not receive the terminal keys or `WAVETERM_JWT`.

In standalone mode, TTYBeam creates its own PTYs. In Wave mode, a writable viewer can also type into existing Wave shells. Those shells may have `WAVETERM_JWT` in their environment, and a writable viewer can print it just like any other environment variable. Give a writable Wave share the same trust you give to local control of that Wave session.

The URL is a bearer credential. There are no accounts, per-viewer roles, or per-session permissions. Revoking access means ending the whole share.

The project has not had a third-party security audit and has no security SLA. See [docs/en/security.md](docs/en/security.md) for the threat model and [SECURITY.md](SECURITY.md) for reporting vulnerabilities.

## Self-hosting

The public relay needs no setup, but it has no SLA and may be slow or blocked in mainland China.

To use your own relay and viewer:

```sh
export TTYBEAM_RELAY="wss://relay.example.com/ws"
export TTYBEAM_VIEWER="https://viewer.example.com"
ttybeam
```

The viewer must also load the same relay in `site/public/config.js`. See [docs/en/self-hosting.md](docs/en/self-hosting.md).

You can run the relay on a machine reachable through Tailscale, or put it behind Cloudflare Tunnel or another trusted TLS reverse proxy. There is no built-in Tailscale switch; both the host and viewer simply point at that TLS address.

## Limits

- One workspace can expose up to 24 terminal sessions and 8 simultaneous viewers.
- A standalone share starts with one host-controlled session. Remote users can close sessions they create.
- Existing Wave panes cannot be closed from the browser. Wave blocks created by the share can be closed from the browser; ending the share also removes those blocks.
- TUI and full-screen programs may not fully recover after a reconnect. TTYBeam replays raw terminal output, not application state.
- The host must remain online. There is no resume after the share ends.
- There are no accounts or audit logs.
- Native Windows is not supported as a host; use WSL.

## Documentation

| Document | Contents |
| --- | --- |
| [Quickstart](docs/en/quickstart.md) | Install, share a workspace, use Wave mode, mobile use |
| [Wave integration](docs/en/wave.md) | Existing panes, two-Wave workflow, version limits |
| [Security](docs/en/security.md) | Keys, URL fragments, relay metadata, Wave JWT risk |
| [Self-hosting](docs/en/self-hosting.md) | Cloudflare relay, viewer, Tailscale and private networks |
| [FAQ](docs/en/faq.md) | Common questions and limits |
| [Protocol](PROTOCOL.md) | v1 wire format |

## Development

Go 1.26.11 or newer is required. The site and relay use Node.js 22; the relay requires 22.12 or newer.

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

The Wave bridge is checked manually against Wave 0.14.5. CI uses a fake local RPC socket
because the Wave desktop app is not available on hosted runners.

## License

[Apache-2.0](LICENSE)
