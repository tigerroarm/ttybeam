# Quickstart

English | [Chinese](../quickstart.md)

TTYBeam keeps a live terminal workspace on your computer and gives you a browser to control it. Start Bash, Zsh, Fish, or any command. The viewer receives terminal input and output, not your desktop.

```sh
ttybeam
```

The command starts `$SHELL`, connects to the relay, and prints a link. Open that link on another device. Shares are writable by default.

## Install

Install script:

```sh
curl -fsSL https://raw.githubusercontent.com/tigerroarm/ttybeam/main/install.sh | sh
```

The script downloads the current platform's archive from the latest GitHub Release, checks it against `SHA256SUMS`, and installs to `~/.local/bin`. Use this path when you want the current release.

Homebrew on macOS and Linux:

```sh
brew install tigerroarm/tap/ttybeam
```

The tap can lag the latest GitHub Release. After installing, run `ttybeam --version`. Homebrew 0.3.2 cannot reach the current public relay; use the install script if that is the version you have. After the script finishes, run `ttybeam --version` again. If it still prints 0.3.2, another copy is earlier on `PATH`. Put `~/.local/bin` first, or remove the older copy. If Homebrew falls back to a source build, run `brew update` to refresh the tap before trying again.

Build from source:

```sh
git clone https://github.com/tigerroarm/ttybeam.git
cd ttybeam
make build
./bin/ttybeam --version
```

Go 1.26.11 or newer is required. Native Windows is not supported as a host; use WSL.

## Choose a shell

The default is `$SHELL`. To choose a shell explicitly:

```sh
ttybeam --shell bash
ttybeam --shell zsh
ttybeam --shell fish
```

The selected shell is also used for terminals created from the browser. To run a specific command instead:

```sh
ttybeam share -- bash -l
ttybeam share -- ssh build-box
ttybeam share -- vim
```

The command after `--` belongs to the first terminal only. If that process exits, the share ends only when no other terminal is still open.

## Share settings

The default lifetime is 30 minutes:

```sh
ttybeam --ttl 45m
ttybeam --ttl 2h
```

The maximum is two hours. A watch-only share omits the input key and disables workspace controls:

```sh
ttybeam --read-only
```

## Use the viewer

The browser opens with a tab for each terminal:

- Click a tab to switch terminals.
- Type in the terminal or use the mobile shortcut row.
- **New terminal** creates another shell on the host.
- A tab with a close button belongs to a terminal created by the share.
- The initial terminal stays open for the life of the share.

Every viewer shares the same workspace. Up to 8 browser connections and 24 terminals are allowed.

## Existing terminals in tmux or Wave

The commands above create terminals owned by TTYBeam. Current source can attach existing panes from tmux or from Wave Terminal 0.14.5. The latest GitHub Release, 0.3.4, still attaches Wave only.

Inside tmux, open a helper pane and run:

```sh
ttybeam attach
```

TTYBeam shares the other panes in the current tmux window and leaves out the pane running the bridge. Ending the share leaves those panes running.

Inside a Wave terminal pane, run the same command:

```sh
ttybeam attach
```

TTYBeam attaches the other terminal panes in the current Wave workspace. It excludes the pane running the bridge, so the command does not share its own terminal.

The browser can switch between the real Wave panes, type into them, and create new Wave terminals. Existing Wave panes have no close button. Terminals created by the share can be closed remotely and are removed when the share ends.

Useful attach options:

```sh
ttybeam attach --read-only
ttybeam attach --ttl 45m
ttybeam attach --workspace WORKSPACE_ID
ttybeam attach --exclude BLOCK_ID --exclude ANOTHER_BLOCK_ID
```

`--workspace` defaults to `WAVETERM_WORKSPACEID`. `ttybeam wave share` remains available as a compatibility alias.

The bridge uses Wave's internal RPC. It is tested against 0.14.5, not a stable public plugin API, and may break after a Wave update. A shell that does not expose a local terminal API cannot be attached; start it with `ttybeam` or `ttybeam share` instead.

## Open in a second Wave window

Copy the full link printed on the source computer, then run this in a Wave terminal pane on the other computer:

```sh
ttybeam wave join 'https://ttybeam.pages.dev/t/<room>#k=...&i=...' --split right
```

`--split` accepts `right`, `down`, or `tab`. The command creates a Wave web pane connected to the same room.

The complete URL, including the secrets after `#`, is stored in Wave's local pane configuration. Treat that pane like a password.

## End a share

A share ends when:

- you press `Ctrl-]` in a normal TTYBeam share;
- you press `Ctrl-C` in the Wave pane running the bridge;
- the host process stops;
- the TTL expires;
- the relay or a required local RPC connection closes.

The link cannot be resumed after the share ends. Wave panes created by the share are removed; existing Wave panes stay open.

## Phone and unreliable networks

Open the normal link in a phone browser. The narrow layout includes Esc, Tab, Ctrl-C, arrow keys, common symbols, and an IME composer.

The viewer reconnects after a short network drop and receives recent output. Full-screen applications may not recover completely. A share cannot be restored after the host process exits.

The public relay may be slow or blocked in mainland China. A self-hosted relay or custom domain changes the entry point; it cannot guarantee reachability across every network.

## Troubleshooting

### The link has no key

The full link must include `#k=...`. Chat clients and document editors sometimes truncate the part after `#`.

If you get a missing-key screen after refreshing, paste the complete original link into the page. It is not stored or sent to the website. A link targeting a different viewer must be opened directly in the browser.

### The viewer cannot connect to the relay

Check that the host and viewer use the same relay. For a self-hosted viewer, also check `window.TTYBEAM_RELAY` in `site/public/config.js`.

### No terminals appear

The host may have exited, the TTL may have expired, or a Wave workspace may have no other terminal panes to attach.

### Typing does nothing

The link came from a `--read-only` share. End it and start another share without that flag.

### `attach` cannot find Wave

Run `ttybeam attach` inside a Wave terminal pane. Wave injects `WAVETERM_JWT`, which the bridge uses to reach its local socket. A normal terminal does not set that variable.

## Continue reading

- [Existing terminals: Wave](wave.md)
- [Security](security.md)
- [Self-hosting](self-hosting.md)
- [FAQ](faq.md)
- [Protocol v1](../../PROTOCOL.md)
