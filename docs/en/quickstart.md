# Quickstart

English | [Chinese](../quickstart.md)

TTYBeam puts a live set of terminal panes in a browser or a second Wave window. The source
computer does not share its desktop. A browser viewer installs nothing. A second Wave window
needs both Wave and TTYBeam because `ttybeam wave join` runs locally.

The two commands most people need:

```sh
ttybeam                    # start a new terminal workspace
ttybeam wave share         # share the other terminal panes in Wave
```

The command prints one link. Open it on another device. Links are writable by default, so the
other person can switch terminals, type commands, and create terminals.

## Install

Homebrew on macOS and Linux:

```sh
brew install tigerroarm/tap/ttybeam
```

If Homebrew cannot find the formula, run `brew update` and try again.

Install script:

```sh
curl -fsSL https://raw.githubusercontent.com/tigerroarm/ttybeam/main/install.sh | sh
```

The script downloads the archive for the current platform from the latest GitHub Release,
checks it against `SHA256SUMS`, and installs to `~/.local/bin`. If that directory is not on
your `PATH`, the script prints the line to add.

Build from source:

```sh
git clone https://github.com/tigerroarm/ttybeam.git
cd ttybeam
make build
./bin/ttybeam --version
```

Go 1.26.11 or newer is required. Native Windows is not supported as a host; use WSL.

## Start a new workspace

```sh
ttybeam
```

This is the same as `ttybeam share`. TTYBeam starts one shell and puts it in a new workspace.
Opening the link shows the terminal tabs, and a writable viewer can type immediately.

Start a specific command:

```sh
ttybeam share -- bash -l
ttybeam share -- vim
```

Watch without input:

```sh
ttybeam share --read-only
```

Standalone mode manages only the terminals it starts. Use Wave mode for terminals that are
already open in Wave.

## Share Wave terminals

Run this inside a Wave terminal pane:

```sh
ttybeam wave share
```

TTYBeam reads the current Wave workspace and attaches its other terminal panes. It excludes
the pane running the bridge. Each browser tab maps to a real Wave pane, and input goes
straight to that terminal.

The default lifetime is 30 minutes, with a maximum of two hours:

```sh
ttybeam wave share --ttl 45m
ttybeam wave share --ttl 2h
```

Read-only share:

```sh
ttybeam wave share --read-only
```

Exclude specific panes:

```sh
ttybeam wave share --exclude BLOCK_ID --exclude ANOTHER_BLOCK_ID
```

Choose another Wave workspace:

```sh
ttybeam wave share --workspace WORKSPACE_ID
```

The default comes from `WAVETERM_WORKSPACEID`.

The browser's **New terminal** action creates a real terminal pane in Wave. Panes created by
the share can be closed from the browser. Existing Wave panes cannot. Those share-created
panes are also removed when the share ends.

The bridge is tested against Wave 0.14.5. It uses Wave's internal RPC, not a public plugin
API, and can break after a Wave update. Standalone mode remains available if that happens.

## Open in a second Wave window

Copy the full link printed on the source computer, then run this in a Wave terminal pane on
the second computer:

```sh
ttybeam wave join 'https://ttybeam.pages.dev/t/<room>#k=...&i=...' --split right
```

`--split` accepts `right`, `down`, or `tab`. The command creates a Wave web pane containing
the same viewer.

The full URL, including the secrets after `#`, is stored in Wave's local pane configuration.
Treat that web pane as a credential when you back up or export the Wave workspace.

## Use the viewer

After opening a link:

- Use the tabs at the top to switch terminals.
- Type in the terminal or use the mobile shortcut row.
- **New terminal** creates another terminal in a writable share.
- A tab with a close button belongs to a terminal created by this share.
- Existing Wave panes have no close button.
- Use the copy control in the header to copy selected terminal text.

A read-only viewer can switch tabs and watch output. It cannot type, create terminals, or
change the workspace.

Terminal output can include prompts, logs, tokens, and source code. A read-only link still
shows all of that to anyone who has the link.

## End a share

A share ends when:

- you press `Ctrl-]` in a standalone share;
- you press `Ctrl-C` in the Wave pane that started the bridge;
- the `ttybeam` process stops;
- the TTL expires;
- the Wave local RPC connection or relay connection closes.

The link cannot be resumed after the share ends. Wave terminal panes created by the share are
removed. Existing Wave panes stay open.

## Phone and unreliable networks

Open the normal link in a phone browser. The narrow layout includes Esc, Tab, Ctrl-C, arrow
keys, and common symbols. For Chinese input, open the IME panel, finish composing locally,
then send the text or send it with Enter.

Terminal traffic is much smaller than screen video, but WSS still depends on packet loss,
latency, DNS, and proxies. The page reconnects and receives recent output after a drop.
Full-screen applications may not recover completely, and a share cannot be restored after
the host process exits.

The public relay may be slow or blocked in mainland China. Self-hosting or a custom domain
changes the entry point; it cannot guarantee reachability across every network.

## Troubleshooting

### The link has no key

The full link must include `#k=...`. Chat clients and document editors sometimes truncate the
part after `#`. Copy it again from the source computer.

### The viewer cannot connect to the relay

Check that the host and viewer use the same relay. For a self-hosted viewer, also check
`window.TTYBEAM_RELAY` in `site/public/config.js`.

### The page opens but no terminals appear

The host process may have exited, the TTL may have expired, or the Wave workspace may have no
other terminal panes to attach.

### Typing does nothing

The link came from a `--read-only` share. End it and start a new share without that flag.

### Wave cannot find the JWT

Run the command inside a Wave terminal pane. `WAVETERM_JWT` is injected by Wave and is not
present in a normal system terminal.

### The Wave bridge stopped after an update

The bridge depends on Wave's internal RPC and is tested against Wave 0.14.5. If the source
side reports an RPC error after a Wave update, use standalone mode or update TTYBeam.

## Continue reading

- [Wave integration](wave.md)
- [Security](security.md)
- [Self-hosting](self-hosting.md)
- [FAQ](faq.md)
- [Protocol v1](../../PROTOCOL.md)
