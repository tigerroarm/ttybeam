# TTYBeam

[简体中文](README.zh-CN.md)

**Share any terminal. Use it anywhere. No screen sharing.**

TTYBeam leaves the shell processes on your computer and puts a live terminal workspace in a browser. Start Bash, Zsh, Fish, or any command. The other device gets terminal input and output, not your desktop.

```sh
ttybeam                 # start $SHELL and print a link
ttybeam --shell zsh     # choose the shell for the whole workspace
ttybeam share -- fish   # run any command instead
```

On another computer or phone, open the control link in your browser. No viewer app or sign-in is needed. The CLI also prints a separate read-only link for people who only need to watch. The host process must stay running; stop it or let the share expire, and the link stops working.

<p align="center">
  <img src="site/public/brand/og.png" alt="TTYBeam terminal workspace in a browser" width="100%">
</p>

[![CI](https://github.com/tigerroarm/ttybeam/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/tigerroarm/ttybeam/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Wire protocol](https://img.shields.io/badge/wire%20protocol-v1-6fbf8b.svg)](PROTOCOL.md)

## What you get

- One browser workspace with up to 24 live terminals.
- Bash, Zsh, Fish, shells with custom startup files, and ordinary CLI programs.
- A writable link by default. `--read-only` removes input and workspace controls.
- Up to 8 simultaneous viewers, all seeing the same sessions.
- A relay that forwards encrypted terminal frames and never receives the share keys.
- No browser extension, desktop capture, or remote-desktop protocol.

Every terminal is a normal PTY owned by the host. TTYBeam does not run your commands in a sandbox or on the relay.

## Common commands

```sh
ttybeam
ttybeam --shell bash
ttybeam --shell zsh
ttybeam --shell fish
ttybeam share -- ssh build-box
ttybeam share --read-only
```

`--shell` starts that shell for the first terminal and for terminals created later from the browser. A command placed after `--` is used only for the first terminal.

The default lifetime is 30 minutes. Use `--ttl 45m` or `--ttl 2h`; the maximum is two hours.

## Existing terminal panes

The commands above start terminals controlled by TTYBeam. Some terminal apps also expose their existing panes through a local API, so TTYBeam can attach those panes as well.

The current source adapters support tmux and Wave Terminal 0.14.5. The latest GitHub Release, 0.3.4, still attaches Wave only; use a build from current `main` for tmux until the next release. Inside tmux, open a helper pane and run:

```sh
ttybeam attach
```

TTYBeam shares the other panes in the current tmux window and leaves out the pane running the bridge. Ending the share stops the bridge and leaves those panes running.

Inside a Wave terminal pane:

```sh
ttybeam attach
```

TTYBeam attaches the other terminal panes in the current Wave workspace and leaves out the pane running the bridge. A writable viewer can switch panes, type into them, and create real Wave terminals. Existing Wave panes cannot be deleted from the browser; only panes created by the share carry a close control.

Compatibility aliases and the two-Wave workflow:

```sh
ttybeam wave share
ttybeam wave join 'https://ttybeam.pages.dev/t/<room>#k=...&i=...' --split right
```

`--split` accepts `right`, `down`, or `tab`. The full viewer URL, including the key fragment, is stored in the local Wave pane configuration. Treat that pane as a credential.

The Wave bridge uses Wave's internal local RPC, not a stable public plugin API. It is tested against Wave 0.14.5 and may break after a Wave update. An already-running shell that does not expose a local control API cannot be attached; start it through `ttybeam` or `ttybeam share` instead.

## Install

Install script:

```sh
curl -fsSL https://raw.githubusercontent.com/tigerroarm/ttybeam/main/install.sh | sh
```

The script downloads the latest GitHub Release, checks the archive against `SHA256SUMS`, and installs to `~/.local/bin`. It follows your shell locale; set `TTYBEAM_LANG=en` or `TTYBEAM_LANG=zh` to choose the installer language. Use this path when you want the current release.

Homebrew:

```sh
brew install tigerroarm/tap/ttybeam
```

The tap can lag the latest GitHub Release. Check `ttybeam --version` after installing. A Homebrew build of 0.3.2 cannot reach the current public relay; if that is the version you have, use the install script instead. After the script finishes, run `ttybeam --version` again. If the shell still reports 0.3.2, another copy is earlier on `PATH`. Put `~/.local/bin` first, or remove the older copy, then check the version once more. Releases publish prebuilt Homebrew bottles for Apple Silicon and Intel macOS when the tap is current. If Homebrew still tries to build from source, run `brew update` to refresh the tap and try again.

From source:

```sh
git clone https://github.com/tigerroarm/ttybeam.git
cd ttybeam
make build
./bin/ttybeam --version
```

TTYBeam runs on macOS, Linux, and Windows through WSL. The browser needs WebSocket and WebCrypto support.

## Security

A writable link is remote shell access. Anyone with it can run commands with the host user's permissions, read files, use credentials available to that user, and change anything that user can change.

Terminal frames use AES-256-GCM. HKDF-SHA256 derives separate output and input keys from the secrets in the URL fragment. A normal browser removes the fragment from the address bar after reading it. The relay forwards ciphertext and connection metadata, but it does not receive terminal plaintext or the share keys.

In Wave attach mode, `WAVETERM_JWT` is used only on the source machine to reach Wave's local socket. TTYBeam does not send it to the relay or viewer. A writable viewer can still print environment variables from a real Wave shell, including `WAVETERM_JWT`, so give that share the same trust as local control of the Wave session.

The URL is a bearer credential. There are no accounts, per-viewer roles, or per-session permissions. Ending the share is the only way to revoke the whole workspace.

The project has not had a third-party security audit and has no security SLA. See [docs/en/security.md](docs/en/security.md) for the threat model and [SECURITY.md](SECURITY.md) for vulnerability reporting.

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
- A share starts with one host-controlled terminal. Viewers can close terminals they create, not the initial terminal.
- Existing Wave panes stay open when the share ends. Wave panes created by the share are removed.
- TUI and full-screen programs may not fully recover after a reconnect. TTYBeam replays raw terminal output, not application state.
- The host must remain online. There is no resume after the share ends.
- There are no accounts or audit logs.
- Native Windows is not supported as a host; use WSL.

## Documentation

| Document | Contents |
| --- | --- |
| [Quickstart](docs/en/quickstart.md) | Install, choose a shell, share a workspace, use the viewer |
| [Existing terminals: Wave](docs/en/wave.md) | Attach Wave panes, two-Wave workflow, version limits |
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

The Wave adapter is checked manually against Wave 0.14.5. CI uses a fake local RPC socket because the Wave desktop app is not available on hosted runners.

## License

[Apache-2.0](LICENSE)
