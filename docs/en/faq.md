# FAQ

English | [Chinese](../faq.md)

## Product

### What is TTYBeam?

TTYBeam puts a live terminal workspace in a browser. A writable link can switch, watch,
and type. A read-only link can switch and watch, but cannot type. It does not stream the
desktop, browser windows, notifications, or other apps.

The main path starts Bash, Zsh, Fish, or another command on the host. Already-running panes
can be attached from tmux or from Wave Terminal 0.14.5.

### Which shells can I use?

Bash, Zsh, Fish, and any executable that works in a normal PTY. Use
`ttybeam --shell bash`, `--shell zsh`, or `--shell fish`. The selected shell is also used for
terminals created from the browser. A command after `--` runs instead of the shell.

### How is this different from screen sharing?

Screen sharing sends an entire desktop, with the terminal as one part of the image. TTYBeam
sends terminal input and output only, so the other person cannot see or operate the rest of
the desktop.

Tokens, logs, source code, and other sensitive content printed in the terminal are still
visible to the person holding the link.

### Does it replace SSH, tmux, or remote desktop?

TTYBeam is for lending a set of live terminals to another device for a short time. Use SSH
for long-term remote login, tmux for sessions that must survive disconnects, and remote
desktop when you need a graphical interface.

TTYBeam does not manage tmux sessions or preserve TTYBeam terminals on its own.

### Does the other device need software?

A browser viewer needs only a browser with WebSocket and WebCrypto support. The optional
`wave join` command runs inside Wave, so that device needs Wave and TTYBeam.

### Does it support Windows?

A host can run in WSL. Native Windows is not supported as a host. Browsers on Windows can
open a viewer.

## Existing terminals: tmux and Wave

### Can it share panes already open in tmux?

Yes, with a build from current `main`. The latest GitHub Release, 0.3.4, still attaches Wave only. Inside tmux, open a helper pane and run:

```sh
ttybeam attach
```

TTYBeam shares the other panes in the current tmux window and leaves out the pane running the
bridge. Ending the share stops the bridge and leaves those panes running.

### Can it share terminals already open in Wave?

Yes. Run this inside a Wave terminal pane:

```sh
ttybeam attach
```

TTYBeam lists the terminal panes in the current workspace, attaches the others, and excludes
the pane running the bridge. `ttybeam wave share` remains available as a compatibility alias.

### What happens when I create a terminal in the browser?

TTYBeam creates a real Wave terminal pane and starts its shell. The pane appears in the Wave
layout and as a tab in the browser.

### Can the browser close an existing Wave pane?

No. Only panes created by this share have a close button. Existing Wave panes remain under
Wave's control, and the host rejects close requests for them.

### Can two Wave windows stay synchronized?

Yes. In the second Wave installation, run:

```sh
ttybeam wave join 'https://ttybeam.pages.dev/t/<room>#k=...&i=...' --split right
```

This creates a web pane connected to the same room. Both Wave windows and ordinary browsers
see the same terminals.

### What opens in the second Wave?

It opens the TTYBeam viewer, not a copy of the source Wave layout. Viewer tabs map to the
shared terminals; the second Wave still manages its own layout.

### Why is the pane running attach missing?

That pane is hosting the bridge. Sharing it would create a loop. Start the share from another
Wave terminal if you want to expose that shell.

### Will it survive a Wave upgrade?

The current bridge is tested against Wave 0.14.5's local RPC. It is not a public plugin API
and has no stable compatibility promise. If Wave changes the RPC, start a new workspace with
`ttybeam` until the bridge is updated.

### What connects the two Wave windows?

The source Wave local RPC reads and writes terminal panes. Both ends still synchronize through
the TTYBeam relay and encrypted terminal data. No desktop image is sent.

## Permissions and security

### Is it writable by default?

Yes. `ttybeam`, `ttybeam share`, and `ttybeam attach` create writable workspaces by default.
Anyone with the link can execute commands in every shared terminal as the host user.

Add `--read-only` for a watch-only share.

### Does the relay or browser receive WAVETERM_JWT?

TTYBeam does not put the token in relay messages or page scripts. It uses the token only to
connect to the local Wave socket.

A writable share exposes a real Wave terminal whose environment usually contains
`WAVETERM_JWT`. The remote user can print it with `env` or another command. Assess a writable
Wave share as handing over the local Wave session.

### What does end-to-end encryption protect?

Terminal data uses AES-256-GCM. HKDF-SHA256 derives separate output and input keys. The relay
forwards ciphertext and control messages, so it cannot read terminal plaintext or obtain the
terminal keys.

The relay still sees room IDs, connection times, traffic volume, authentication hashes, and
other metadata. A person who controls the host, browser, or an extension can also see
plaintext.

### Can the relay alter terminal content?

Without keys, it cannot forge valid new terminal data. It can fail connections, delay or drop
messages, and observe metadata it produces or forwards.

### What if a share link leaks?

End the share. The current implementation has no way to remove one viewer while keeping the
room alive.

If a terminal has already printed a password or token, closing the page does not revoke it.
Rotate the credential in the relevant system.

### Can output from before the share appear?

The normal mode replays output from terminals TTYBeam started after the share began. The Wave
adapter reads each pane's current snapshot, up to 512 KiB by default, so older output can
appear in the viewer.

Use a smaller `--snapshot-size` to limit the initial replay.

### Can I copy terminal text?

Select text and use the viewer copy button or the system selection menu. Terminal requests to
write the clipboard through OSC 52 are blocked and produce a notice.

### Are dangerous ANSI sequences or commands filtered?

No. TTYBeam forwards raw terminal bytes for xterm.js to interpret. OSC 52 clipboard writes are
blocked; other escape sequences are not uniformly sanitized. Shell commands run with the
source user's permissions.

## Sessions and limits

### What is the default lifetime?

Thirty minutes, with a maximum of two hours. Use `--ttl 45m` or `--ttl 2h`. While a share is
running, the host can press Ctrl-_ to add 30 minutes, without going past two hours from the
start.

### How many terminals and viewers are allowed?

At most 24 terminals and 8 simultaneous browser connections. The relay rejects a ninth
browser connection.

### Why can't the browser resize the host terminal?

The viewer does not resize the terminal the host is already using. That terminal keeps the
host size, and existing Wave panes keep their Wave size. A terminal created from the browser
uses the current viewer size, so a phone can open a shell that fits its screen. In a tmux
share, that new pane is split from the helper pane running `ttybeam attach`. Later host
window changes do not resize that new terminal.

A narrow phone keeps the host terminal at a readable size and scrolls sideways when that
terminal is wider than the screen. The browser does not resize the source terminal the host
is sitting in. A terminal created from the phone uses the phone size, so it does not need
that sideways scroll.

### What happens if the host disconnects, sleeps, or exits?

If the host process exits or the TTL expires, the share ends. Exiting the first shell ends the share only when no other terminal is still open. If only the relay connection drops, the host tries to resume the same room for about a minute. Only that host process can resume; a share link cannot take over the room. Viewers stay on the last screen, typing pauses, and the terminals return after the host comes back.

### Why is a TUI incomplete after reconnect?

TTYBeam replays raw terminal bytes. It does not preserve the internal state of vim, htop,
lazygit, or other full-screen programs. Reconnect restores bytes already in the output
buffer. Reopen the program or create a terminal when you need a complete redraw.

## Phones and networks

### Can I type from a phone?

Yes, with a writable link. Phone layouts, including landscape, include shortcut keys and an
IME panel. A read-only link can only watch.

### How do I send Chinese input?

Open the IME panel, finish composing in the local input method, then send the text or send it
with Enter. This avoids feeding the input method's composition state directly into xterm.js.

Behavior varies by browser, input method, and terminal program.

### Does it work on a weak connection?

Terminal traffic is usually much smaller than video. Packet loss, DNS, proxies, and TLS
failures can still slow or drop the connection. The page reconnects and receives a snapshot;
it cannot restore a host process that has exited.

### Is it reliable in mainland China?

The public relay defaults to the custom-domain entry and keeps `workers.dev` as a fallback.
Neither promises mainland reachability. Self-hosting changes the entry point; cross-border
links, DNS, and corporate networks can still affect the connection.

## Installation and self-hosting

### Homebrew cannot find the formula

Run `brew update` and try again. If it is still missing, use the install script or build from
source. Release builds include prebuilt macOS bottles; if Homebrew starts a source build or
stops at a Command Line Tools check, the tap is stale. Run `brew update` and retry, or use the
install script.

If `brew` installs an older version than the latest GitHub Release, use the install script.
The tap updates after the release bottles, and a failed tap push leaves Homebrew on the
previous formula. A Homebrew build of 0.3.2 cannot reach the current public relay.
After the script installs to `~/.local/bin`, run `ttybeam --version`. If the shell still
prints 0.3.2, an older copy is earlier on `PATH`. Put `~/.local/bin` first, or remove that
older copy, then check the version again.

### The install script failed

Check access to GitHub and whether the latest release contains an archive for your platform
and `SHA256SUMS`. If GitHub is unavailable, build from source.

### Can I self-host it?

Yes. The relay is a Cloudflare Worker with a Durable Object, and the viewer is a static site.
See [Self-hosting](self-hosting.md).

### How do I use Tailscale?

There is no `--tailscale` flag. Run the relay on a machine reachable in the tailnet, or expose
it with `tailscale serve`, then point both the CLI and viewer at that `wss://` address.
Tailscale remains responsible for identity and access control.

### Is there an availability commitment?

No. The project is in `0.x`, and neither the public relay nor the self-hosting examples
promise uptime, regional coverage, or recovery time.

### Is TTYBeam an official Wave project?

No. TTYBeam is independent. The Wave team did not participate in development and does not
endorse it.

## Feedback

Open a GitHub issue for ordinary bugs and feature requests, and remove real links, secrets,
and sensitive terminal output. Report security problems privately:

<https://github.com/tigerroarm/ttybeam/security/advisories/new>
