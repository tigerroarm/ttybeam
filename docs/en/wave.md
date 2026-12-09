# Attach existing terminals: Wave

English | [Chinese](../wave.md)

TTYBeam normally starts its own Bash, Zsh, Fish, or other command. This page covers the optional adapter for terminal panes that are already running in Wave Terminal 0.14.5.

## Attach the current workspace

Run this in a Wave terminal pane:

```sh
ttybeam attach
```

TTYBeam reads the current Wave workspace, attaches its other terminal panes, and excludes the pane running the bridge. Open the printed link in a browser.

`ttybeam wave share` is a compatibility alias for the same command.

Shares are writable by default. A browser can:

- switch between Wave terminal panes;
- send input to the selected terminal;
- click **New terminal** to create a real Wave terminal pane;
- close panes created by this share.

Existing Wave panes have no close control. Wave owns their lifecycle; the browser only reads and writes terminal data.

Read-only share:

```sh
ttybeam attach --read-only
```

A read-only viewer can switch tabs and watch all panes. It cannot type, create terminals, or close anything.

Select a workspace or exclude panes:

```sh
ttybeam attach --workspace WORKSPACE_ID
ttybeam attach --exclude BLOCK_ID --exclude ANOTHER_BLOCK_ID
```

`--workspace` defaults to `WAVETERM_WORKSPACEID`.

## Create terminals from the browser

The browser's **New terminal** action calls Wave's local RPC to create a terminal pane in the current tab and start its shell. The pane appears in Wave like any terminal created there.

Panes created by the share carry a `closable` marker. TTYBeam asks Wave to delete those panes when a viewer closes them or when the share ends. Existing panes do not carry that marker, and the host rejects a forged close request.

## Open in a second Wave window

Copy the full link from the source computer, then run this in a Wave terminal pane on the other computer:

```sh
ttybeam wave join 'https://ttybeam.pages.dev/t/<room>#k=...&i=...' --split right
```

`--split` accepts `right`, `down`, or `tab`. The command creates a Wave web pane connected to the same room. Both Wave windows and ordinary browsers see the same terminals.

The full URL is written to Wave's local pane configuration. `#k` and `#i` are the output and input secrets. Treat the pane and any exported or backed-up workspace configuration as credentials.

`wave join` opens the TTYBeam viewer; it does not copy the source Wave layout. The second Wave still manages its own window and pane layout.

## Wave RPC and version support

Wave injects `WAVETERM_JWT` into terminal processes it starts. TTYBeam uses that token to connect to the local Wave socket and:

- list blocks in the current workspace;
- subscribe to terminal output;
- send input and resize requests;
- create and delete panes created by the share;
- create the web pane used by `wave join`.

The bridge is tested against Wave 0.14.5. It uses Wave's internal RPC, not a public plugin API. A Wave update can change the RPC and break attachment.

A writable share exposes the real Wave shell. That shell can print `WAVETERM_JWT` and other environment variables. TTYBeam does not put the token in relay traffic, but a remote user with shell access can read it from the shell. See [Security](security.md).

An already-running shell in another terminal app cannot be attached unless that app exposes a local terminal API. Start a new shared shell with `ttybeam` or `ttybeam share`.

## Compare with a new TTYBeam workspace

| Item | `ttybeam` / `ttybeam share` | `ttybeam attach` |
| --- | --- | --- |
| Terminal source | New PTYs started by TTYBeam | Existing panes in Wave 0.14.5 |
| Shell choice | `$SHELL`, `--shell`, or a command | The shell already running in each Wave pane |
| New terminal from browser | New host PTY | New real Wave pane |
| Close from browser | Viewer-created terminals can close | Share-created Wave panes can close |
| Needs Wave | No | Yes, and the command must run inside Wave |
| Compatibility | TTYBeam and the host terminal | Also depends on Wave's internal RPC |

## Troubleshooting

### The pane running attach is missing

That pane hosts the bridge. Sharing it would create a loop. Start the share from another Wave terminal if you want to expose that shell.

### `WAVETERM_JWT` is missing

Run `ttybeam attach` inside a Wave terminal pane. A normal system terminal does not receive the variable.

### The bridge stopped after a Wave update

The adapter is tested against Wave 0.14.5 and may fail after an RPC change. Use `ttybeam` with a new shell until the adapter is updated.

### A viewer cannot authenticate

Use the complete link, including `#k=...&i=...`. For a Wave web pane created with `wave join`, keep the full URL in the local pane configuration.

## Independence

TTYBeam is an independent project. The Wave team did not participate in development and does not endorse it.
