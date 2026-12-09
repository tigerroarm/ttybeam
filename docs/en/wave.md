# TTYBeam and Wave Terminal

English | [Chinese](../wave.md)

TTYBeam can attach the terminal panes already open in the current Wave workspace. You run a
command in one pane, and a browser or a second Wave window can see and operate the same
panes. TTYBeam does not create a blank replacement workspace for this mode.

You can also run `ttybeam` without Wave to start a standalone terminal workspace. The last
section compares the two modes.

## Start a share

Run this in any Wave terminal pane:

```sh
ttybeam wave share
```

TTYBeam reads the current Wave workspace, lists its other terminal panes, and excludes the
pane running the bridge. Open the printed link in a browser.

Shares are writable by default. A browser can:

- switch between Wave terminal panes;
- send input to the selected terminal;
- click **New terminal** to create a real Wave terminal pane;
- close panes created by this share.

Existing Wave panes have no close control. Wave still owns their lifecycle; the browser only
reads and writes terminal data.

Read-only mode:

```sh
ttybeam wave share --read-only
```

A read-only viewer can switch tabs and watch all panes. It cannot type, create terminals, or
close anything.

Exclude panes from the share:

```sh
ttybeam wave share --exclude BLOCK_ID --exclude ANOTHER_BLOCK_ID
```

Choose another workspace:

```sh
ttybeam wave share --workspace WORKSPACE_ID
```

The default comes from `WAVETERM_WORKSPACEID`.

## New terminals and close policy

The browser's **New terminal** action calls Wave's local RPC to create a terminal pane in the
current tab and start its shell. The pane appears in Wave like any terminal created there.

Panes created by the share carry a `closable` marker. TTYBeam asks Wave to delete those panes
when the browser closes them, and removes any that remain when the share ends.

Existing Wave panes do not carry that marker. The host rejects a forged close request even if
a viewer sends one. Close those panes in Wave.

## Open in a second Wave window

In a terminal pane on the second Wave installation:

```sh
ttybeam wave join 'https://ttybeam.pages.dev/t/<room>#k=...&i=...' --split right
```

TTYBeam creates a web pane in the current tab and opens the full viewer link. `--split`
accepts:

```text
right   split to the right
down    split below
tab     keep the current layout
```

The full URL is written to Wave's local pane configuration. `#k` and `#i` are the output and
input secrets, so the web pane is itself a credential. Include that risk when backing up,
exporting, or sharing a Wave workspace.

`wave join` opens an ordinary web pane; the browser page renders the terminal. The receiving
device needs Wave and TTYBeam for this command. A browser-only viewer needs neither.

## Wave local RPC and version support

Wave injects `WAVETERM_JWT` into terminal processes it starts. TTYBeam uses that token to
connect to the local Wave socket and:

- list panes in the current workspace;
- read terminal snapshots;
- subscribe to terminal output;
- write input to terminals;
- create and delete panes created by the share;
- read tab names;
- create the web pane used by `wave join`.

The current bridge is tested against Wave 0.14.5. It uses Wave's internal RPC, not a public
plugin API, and has no stable compatibility guarantee. A change to command names, fields, or
permissions in Wave can break it.

The JWT stays on the local WebSocket. TTYBeam does not put it in relay messages or page
scripts. A writable share still exposes the real Wave shell, and the remote user can print
the environment variable. Treat that with the same trust as handing over local control of
the Wave session. See [Security](security.md).

## Differences from standalone mode

| Item | `ttybeam` / `ttybeam share` | `ttybeam wave share` |
| --- | --- | --- |
| Terminal source | Shells started by TTYBeam | Existing panes in the current Wave workspace |
| Browser input | Enabled by default | Enabled by default |
| New terminal from browser | New TTYBeam terminal | New real Wave terminal pane |
| Close from browser | Initial terminal stays; viewer-created terminals can close | Existing Wave panes stay; share-created panes can close |
| Needs Wave | No | Yes, and the command must run inside Wave |
| Stability | TTYBeam and the local terminal only | Also depends on Wave's local RPC |

## Common questions

### Why is the current pane missing from the viewer?

`ttybeam wave share` excludes the pane running the bridge. Sharing that pane would create a
loop back into the bridge. Start the share from another Wave terminal if you want to expose
that shell.

### Why is the New terminal button missing?

Check whether the link came from a `--read-only` share, and confirm the host process is still
running.

### The pane exists in Wave but the browser shows no output

Confirm the source process is alive and the Wave version is still close to 0.14.5. TTYBeam
ends the whole share when the bridge connection drops, so the viewer does not stay on a stale
snapshot.

### Do two Wave windows see the same terminals?

Yes. The web pane opened by `wave join` connects to the same room and key material. Output,
input, and newly created terminals synchronize with the source Wave workspace.

## Acknowledgements

TTYBeam's Wave integration follows the pane, terminal, and RPC design of
[Wave Terminal](https://github.com/wavetermdev/waveterm). TTYBeam is an independent project.
The Wave team did not participate in development and does not endorse it.
