# Security policy

English | [Chinese](SECURITY.zh-CN.md)

TTYBeam sends a real terminal workspace to a browser. One share can contain multiple terminal
sessions. Shares are writable by default, so a person with the link can execute commands,
create sessions, and operate every session in the workspace. Treat a writable link like SSH
access to the host user.

## Report a vulnerability

Do not disclose any of the following in a public issue:

- bypassing read-only mode;
- forging or replaying encrypted frames;
- recovering a key from a link, log, or relay;
- remote execution of commands on the host;
- XSS, clipboard injection, or a browser terminal escape;
- joining a room without authorization.

Use the repository's **Security → Report a vulnerability** private form. If that entry point
is unavailable, contact the maintainer through the public profile and provide only a minimal
reproduction. Do not attach real keys or production data.

## Security model

- Terminal content is encrypted end to end with AES-256-GCM between the host and viewer. All
  terminals in a workspace use the same workspace key material, with session IDs separating
  their data.
- HKDF-SHA256 derives separate output and input keys from the secrets in the link.
- Keys exist only in the URL fragment and are not sent to the static site server in HTTP
  requests.
- The relay stores room state, an authentication hash, connection state, and ciphertext
  forwarding counts.
- A writable link contains an input key. `--read-only` creates a watch-only link with no
  input capability.
- A writable viewer can switch terminals, type into every terminal, create terminals, and
  close terminals created by the share.
- One workspace exposes at most 24 terminals and 8 browser connections. The initial
  standalone terminal ends only when the whole workspace ends.
- Wave mode attaches existing terminal panes in the current Wave workspace. The browser can
  create real Wave terminals and close panes created by the share. Wave still owns existing
  panes.
- Wave local RPC uses `WAVETERM_JWT`. TTYBeam does not send the token to the relay or page,
  but a writable share exposes the real Wave shell and the remote user can print it.
- The workspace ends when the host exits, the share is stopped locally, the TTL expires, or
  the connection is closed. Existing Wave panes stay; Wave panes created by the share are
  removed.
- The current viewer does not send resize events; the host terminal size remains
  authoritative.
- `ttybeam wave join` stores the full link, including the fragment, in Wave's local pane
  configuration.
- Standalone mode manages only terminals started by TTYBeam. Wave mode uses a version-pinned
  local RPC bridge.

## Not a security boundary

- TTYBeam is not an operating-system sandbox. A writable link can see and operate everything
  available to the source user in every shared terminal.
- The URL fragment stays out of ordinary access logs, but anyone with the full link can join
  the workspace.
- End-to-end encryption protects terminal frames only. Secrets deliberately printed in a
  terminal are shown to anyone with the link.
- Browsers, operating systems, DNS, and malicious extensions remain their own security
  boundaries.

## Supported versions

The project is in `0.x`. Security fixes are provided for the latest release and the `main`
branch.
