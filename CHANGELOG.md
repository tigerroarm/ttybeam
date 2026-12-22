# TTYBeam Changelog

English | [Chinese](CHANGELOG.zh-CN.md)

This project follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.3.5] - 2026-12-22

### Added

- Let the host extend a running share by 30 minutes with Ctrl-_, up to two hours from the start.
- Let the host switch the local view to a terminal created from the browser with Ctrl-\.
- Attach the other panes in the current tmux window with `ttybeam attach`.
- Let an attach share reprint its links with Ctrl-^, stop with Ctrl-], and end when no shared pane remains.

### Fixed

- Keep the share running when the first shell exits and another terminal is still open.
- Create a browser terminal at the viewer size, and leave that size alone when the host window changes.
- Keep trying to resume a dropped host connection for the same minute the relay keeps the room.
- Stop telling a failed install lookup to pin the old 0.3.2 release.
- Keep phone shortcut keys and the input panel available in landscape, and keep the terminal above the on-screen keyboard.
- Create a tmux pane from a narrow viewer at that viewer width, without resizing the other shared panes.
- Keep a phone view of the host terminal at a readable size, and scroll sideways when that terminal is wider than the screen.
- Warn if PATH still resolves to another executable after installation without executing or removing it.
- Keep the workspace's writable-link permissions and trust warning visible in compact layouts.
- Prevent terminal-creation/shutdown races in attach mode without stopping the original attached panes.

## [0.3.4] - 2026-12-21

### Fixed

- Keep a share alive for a short window after the host relay connection drops, and let only that host process resume the room.
- Resume only on the relay that already holds the room, and close the room if the host stops while it is reconnecting.
- Pause viewer input while the host is away, and tell viewers when the host returns.
- Let the host show the share links again with Ctrl-^.
- Reconnect a viewer as soon as the page becomes visible again or the browser is restored from the back-forward cache.

## [0.3.3] - 2026-12-21

### Fixed

- Keep a share alive when a viewer join or a slow relay fills the host outbound queue.
- Flush `session/ended` before the host closes the relay socket.
- Fall back to the documented custom-domain relay when the default `workers.dev` entry is unreachable.
- Use the healthy custom-domain relay as the public default, and keep `workers.dev` as the fallback. The `workers.dev` health check can still return Cloudflare error 1101 after a successful deploy.
- Keep the reconnect output high-water mark on manual retry, and treat `room_closed` / `room_expired` as an ended workspace.
- Reject host names the relay cannot accept, and align fractional TTLs to whole seconds.
- Resize every local PTY on host window changes, subscribe to Wave panes before taking snapshots, and keep Wave embed/language query parameters during paste recovery.
- Refuse Wave attach when the bridge pane cannot be identified, and keep input writes from racing a closed terminal.
- Retry the healthy public relay after a later viewer reconnect, and retry twice when a room is not ready yet.
- Let a phone scroll a wide host terminal, keep status toasts off the shortcut row, and add paste plus Ctrl-D, Ctrl-Z, and Ctrl-L.
- Stop a newly created terminal from switching every other viewer's active tab.
- Document that Ctrl-] ends a share and Ctrl-C goes to the shared terminal.
- Do not label a reloaded viewer as read-only before the original link is pasted back.

## [0.3.2] - 2026-12-11

### Fixed

- After a viewer refresh, explain how to resume with the original share link without storing its key.
- Rebuild the CLI with Go 1.26.12 and update x/net to v0.64.0.

## [0.3.1] - 2026-12-10

### Fixed

- Wait for the host workspace to be ready, and keep the active terminal when reconnecting.
- Keep terminal output responsive during large bursts and show short terminal histories sooner on slow links.
- Make control and read-only links easier to distinguish and recover a missing link fragment without storing the key.

## [0.3.0] - 2026-12-09

### Added

- TTYBeam is now terminal-first. `ttybeam`, `ttybeam --shell bash|zsh|fish`, and
  `ttybeam share -- <command>` create a general remote terminal workspace.
- `--shell` selects the shell for the first terminal and for terminals created later from
  the browser.
- `ttybeam attach` is the generic entry point for terminal applications that expose an
  existing-pane API. Wave Terminal 0.14.5 is the first adapter.
- Homebrew release bottles for Apple Silicon and Intel macOS, so installation pours a
  prebuilt binary instead of requiring a local compile.

### Changed

- The primary product flow is now Bash, Zsh, Fish, or any command. Wave is an optional
  adapter for existing panes, not the main product.
- `ttybeam wave share` remains a compatibility alias for `ttybeam attach`. The two-Wave
  workflow remains available through `ttybeam wave join`.
- The website, README, quickstart, FAQ, security guide, and self-hosting guide now document
  the general terminal workspace first.

### Fixed

- Terminals created from the browser now keep the shell selected with `--shell` instead of
  falling back to `$SHELL`.
- Homebrew no longer falls into a source-build check when a matching bottle is available.

## [0.2.0] - 2026-12-08

### Added

- `ttybeam wave share` attaches existing terminal panes in the current Wave workspace and
  excludes the pane running the bridge. The browser can switch and type into those real Wave
  panes and create real Wave terminals.
- `ttybeam wave join` creates a web pane in a second Wave window with `right`, `down`, or
  `tab` placement. Two Wave windows can operate the same terminal set.
- One link exposes multiple terminals as browser tabs. A writable link can create, switch,
  and type into terminals and close terminals created by the share.
- `--read-only` creates a watch-only workspace link with no input, creation, or close
  controls.
- A bilingual website, full protocol documentation, and self-hosting and security guides.
- GitHub Actions for tests, race checks, vulnerability scanning, site builds, relay
  dry-runs, release packaging, and Cloudflare deployment.

### Changed

- Shares are writable by default, replacing the single read-only terminal model with an
  operable multi-terminal workspace.
- A workspace exposes at most 24 terminals and 8 browser connections. The initial standalone
  terminal and existing Wave panes cannot be closed independently from the browser.
- The Wave bridge is tested against Wave 0.14.5, uses Wave's internal RPC, and is not
  presented as a stable public plugin API.
- CLI help, terminal panels, and the installer follow `LC_ALL`, `LC_MESSAGES`, or `LANG`,
  defaulting to English. The installer also accepts `TTYBEAM_LANG`.

### Security

- Terminal data uses AES-256-GCM. HKDF-SHA256 derives separate output and input keys from the
  link secrets.
- The relay forwards ciphertext and control messages and cannot read terminal content or
  `WAVETERM_JWT`.
- Secrets exist only in the URL fragment. A normal browser removes the fragment after reading
  it; a Wave pane created by `wave join` keeps the full URL because Wave writes it back into
  local pane configuration.
- Read-only links have no input key. Writable links can input and control every terminal in
  the workspace.
- A writable Wave share can expose `WAVETERM_JWT` through the shell environment. The
  documentation treats this with the same risk as handing over local Wave control.
- Browser connections receive relay-generated temporary identities. Input and output frames
  use authenticated sequences that reject duplicates and regressions.
- A new connection first receives a directed `workspace` anchor bound to its random identity,
  then per-terminal `meta` and snapshots. Replay does not clear existing browsers or duplicate
  output.
- Each terminal keeps at most 2 MiB of replay data. Wave attach snapshots default to at most
  512 KiB.
- Large pastes are split on UTF-8 boundaries before they reach the relay frame limit.
- Mobile sizes the local xterm without scaling the DOM, keeps long lines selectable and
  copyable without page overflow, and does not change host terminal size.
- Automatic browser reconnect retains the accepted output high-water mark, reducing the
  ability of a malicious relay to replay old first frames.
- The host uses a bounded asynchronous send queue and ends the workspace on relay upstream
  congestion instead of blocking the local terminal.

## [0.1.0] - 2026-12-06

### Added

- One command to expose a real PTY to a browser.
- Read-only links and explicit writable links.
- AES-256-GCM end-to-end encryption with a relay that forwards ciphertext and control
  messages.
- Cloudflare Workers + Durable Objects relay.
- xterm.js browser viewer with mobile keyboard support and reconnect.
- A bilingual website and protocol and self-hosting documentation.
- Local `Ctrl-]` to end a share immediately; `Ctrl-C` is still forwarded to the shared shell.

### Security

- Secrets exist only in the URL fragment.
- The viewer removes the fragment from the address bar after reading it; a reload requires
  the original link.
- Read-only is the default and shared input is explicit.
- The viewer does not send resize events and does not change the host terminal size.
- Browser connections receive relay-generated temporary identities. Input and output frames
  use authenticated sequences that reject duplicates and regressions.
- New viewer `meta` and snapshots use directed replay so existing viewers are not cleared or
  sent the same output twice.
- Every viewer connection first validates a directed `meta` anchor bound to its random
  identity before processing broadcasts.
- Large pastes are split on UTF-8 boundaries to stay below the relay frame limit.
- Mobile sizes the local xterm without scaling the DOM, avoids horizontal overflow, and does
  not change the host PTY size.
- Automatic reconnect retains the accepted output high-water mark.
- The host uses a bounded asynchronous send queue and ends the session on relay upstream
  congestion instead of blocking the local PTY.

[0.3.5]: https://github.com/tigerroarm/ttybeam/releases/tag/v0.3.5
[0.3.4]: https://github.com/tigerroarm/ttybeam/releases/tag/v0.3.4
[0.3.3]: https://github.com/tigerroarm/ttybeam/releases/tag/v0.3.3
[0.3.2]: https://github.com/tigerroarm/ttybeam/releases/tag/v0.3.2
[0.3.0]: https://github.com/tigerroarm/ttybeam/releases/tag/v0.3.0
[0.2.0]: https://github.com/tigerroarm/ttybeam/releases/tag/v0.2.0
[0.1.0]: https://github.com/tigerroarm/ttybeam/releases/tag/v0.1.0
