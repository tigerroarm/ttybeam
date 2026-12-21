# TTYBeam Wire Protocol v1

English | [Chinese](PROTOCOL.zh-CN.md)

TTYBeam deliberately uses a narrow protocol: one relay room carries one terminal workspace,
and a workspace can contain multiple terminal sessions. The relay owns rooms, connection
identity, and message forwarding. Terminal content is end-to-end encrypted between the host
and viewers. The relay parses frame types and routing headers only; it never receives session
IDs, ANSI, PTY data, or command plaintext. This document describes the v1 wire contract for
v0.3.0.

## 1. Workspace material

For each share, the host creates this material locally:

```text
room_id     = base64url(random 12 bytes)
out_secret  = base64url(random 32 bytes)
in_secret   = base64url(random 32 bytes)  // writable shares only
auth        = hex(sha256(UTF-8(out_secret)))
```

`ttybeam` and `ttybeam share` create writable workspaces by default; `--read-only` creates a
watch-only workspace. `out_secret` is the base64url text in the link. Hashing and HKDF use
the UTF-8 bytes of that text directly, without decoding base64url first. Host, viewer, and
relay tests must use the same convention.

Links:

```text
read-only: https://<viewer>/t/<room_id>#k=<out_secret>
writable:  https://<viewer>/t/<room_id>#k=<out_secret>&i=<in_secret>
```

The fragment after `#` is not sent to the site server. A normal browser viewer reads `#k`
and `#i`, then immediately removes the fragment with `history.replaceState`; the keys remain
in page memory and closures. Reloading requires the original host link. A Wave pane created
by `wave join` keeps the full URL because Wave writes the current URL back into its local
pane configuration. One writable link opens the whole workspace; multiple sessions do not
create multiple rooms and do not need separate links.

## 2. Relay WebSocket

Connection:

```text
wss://<relay>/ws?room=<room_id>
```

Send a JSON hello within five seconds:

```json
{
  "v": 1,
  "t": "hello",
  "role": "host",
  "auth": "<hex sha256(out_secret)>",
  "ttl": 1800,
  "name": "difan's MacBook"
}
```

Viewer:

```json
{
  "v": 1,
  "t": "hello",
  "role": "viewer",
  "auth": "<hex sha256(out_secret)>",
  "name": "phone browser"
}
```

The relay assigns each successful viewer connection an unpredictable identity:

```text
viewer_id = base64url(random 16 bytes)  // exactly 22 ASCII characters
```

The alphabet is `[A-Za-z0-9_-]`. Empty, truncated, padded, or overlong values are invalid.
`viewer_id` identifies a connection; it is not a permission token and a viewer cannot choose
it in hello.

Relay control messages:

```json
{"v":1,"t":"ready","role":"host","room":"..."}
{"v":1,"t":"ready","role":"viewer","room":"...","viewer_id":"<22 chars>"}
{"v":1,"t":"peer","event":"join","name":"...","viewer_id":"<22 chars>"}
{"v":1,"t":"peer","event":"leave","name":"...","viewer_id":"<22 chars>"}
{"v":1,"t":"error","code":"room_full","message":"..."}
```

The host's `ready` has no `viewer_id`. The host learns viewer identities from `peer join` and
removes them on `peer leave`. Rules:

- The first successful host hello creates the room.
- Reject missing rooms, bad authentication, duplicate hosts, and more than eight viewers.
- One room carries one workspace. A workspace has at most 24 terminal sessions. The host
  enforces that limit; the relay does not parse session IDs or count sessions.
- A normal host close ends the room immediately. If the host connection drops unexpectedly, the room stays open for 60 seconds so the same host can resume. The host hello carries a resume hash that is not part of either share link. A share-link holder cannot become the host. Viewers stay connected during that window and are told when the host is away. If the host does not return, the room closes. A reconnect hello sets `resume_only` and must not create a new room.
- The default TTL is 30 minutes; the maximum is two hours.
- After hello, the host may send `{"v":1,"t":"extend","ttl":<seconds>}`. The relay extends the room only up to two hours from when the room was created, updates every connection, and replies `{"v":1,"t":"extended","ttl":<remaining seconds>}`. Viewers still cannot send text after hello.
- Each room uses one Cloudflare Durable Object instance.
- After a successful hello, the relay's first server message must be `ready`. A viewer must
  not send or process binary frames before `ready`.
- A viewer WebSocket accepts only one valid `ready`. Duplicate `ready` messages are ignored
  and must not reset input sequences or the accepted output high-water mark.
- Before forwarding any binary frame from a viewer to the host, the relay must first write
  the matching `peer join` on the host WebSocket, so the host reads the join before input.
- After a viewer joins, the host's first ciphertext must be a `0x03` `workspace` frame
  directed to that viewer. The viewer must not process broadcast output before it. That frame
  is also the application-layer anchor for the connection.

## 3. Binary frames

After hello, only binary WebSocket frames are allowed. Integers are unsigned 8-byte
big-endian values. All plaintext headers count toward the relay's 128 KiB frame limit:

```text
byte 0: frame_type

0x01  host -> all viewers
      type | seq:u64 | nonce:12 | ciphertext + tag:16

0x02  viewer -> host
      type | viewer_id:22 ASCII | seq:u64 | nonce:12 | ciphertext + tag:16

0x03  host -> one viewer
      type | target_viewer_id:22 ASCII | seq:u64 | nonce:12 | ciphertext + tag:16
```

Semantics:

- `0x01` is live broadcast output for one session; the relay sends it to every current
  viewer. The encrypted JSON `sid` identifies the session.
- `0x03` is directed output used for `workspace`, per-session `meta` and snapshots, and later
  unicast state. The relay sends it only to the target viewer. A valid target that has left
  may be dropped safely; an invalid target header is a protocol error.
- The `viewer_id` in `0x02` must match the current connection identity assigned by the relay.
  The relay checks only this plaintext routing header and does not parse the ciphertext.
- A complete binary frame, including the `0x03` target header, has a maximum size of 128 KiB
  inclusive. Anything larger is rejected.

### 3.1 Keys

```text
output_key = HKDF-SHA256(
  ikm  = out_secret,
  salt = room_id,
  info = "ttybeam/v1/output",
  len  = 32
)

input_key = HKDF-SHA256(
  ikm  = in_secret,
  salt = room_id,
  info = "ttybeam/v1/input",
  len  = 32
)
```

### 3.2 AAD and sequences

The `<seq>` value in AAD is always unsigned decimal ASCII with no leading zeroes:

```text
broadcast output:
"ttybeam/v1/" + room_id + "/output/" + <seq>

directed output:
"ttybeam/v1/" + room_id + "/direct/" + target_viewer_id + "/" + <seq>

viewer input:
"ttybeam/v1/" + room_id + "/input/" + viewer_id + "/" + <seq>
```

- Host broadcast and directed output share one monotonically increasing global
  `output_seq`. Gaps can appear between different viewers.
- Each viewer WebSocket starts input at `seq=0` and increments independently for each input
  frame.
- The host records the last authenticated input sequence for each joined `viewer_id`.
  Duplicate, regressed, unknown, departed, or malformed identities are dropped. A new viewer
  connection receives a new `viewer_id` and starts at zero.
- The host keeps tombstones for `viewer_id` values that left during the current host session.
  A delayed `peer join` cannot revive old sequence state.
- On each connection, the viewer must first receive a `workspace` frame directed to its
  current random `viewer_id` before processing broadcast output. The AAD uses that current
  `viewer_id`, so a malicious relay cannot turn an old broadcaster frame or a frame for
  another viewer into this anchor. After the anchor, only strictly increasing sequences are
  accepted. Browser reconnect also retains its accepted high-water mark.
- The `seq` inside a JSON snapshot chunk is a replay chunk index, separate from the outer
  global `output_seq`.
- Every session in a workspace shares the output and input keys. JSON `sid` values separate
  sessions. Authentication state belongs to the workspace connection, not to independent
  per-session counters.

### 3.3 Plaintext JSON

The ciphertext contains UTF-8 JSON:

```json
{"t":"workspace","name":"host","writable":true,"ttl":1800,"sessions":[{"id":"<sid>","title":"~/code","cols":120,"rows":36,"closable":false,"kind":"pty"}]}
{"t":"session","event":"add","session":{"id":"<sid>","title":"Terminal 2","cols":120,"rows":36,"closable":true,"kind":"pty"}}
{"t":"session","event":"remove","session":{"id":"<sid>","title":"Terminal 2","cols":120,"rows":36,"closable":true,"kind":"pty"}}
{"t":"session","event":"error","message":"..."}
{"t":"session","event":"ended","message":"..."}
{"t":"meta","sid":"<sid>","cols":120,"rows":36,"title":"~/code","ttl":1800,"writable":true}
{"t":"snapshot","sid":"<sid>","seq":0,"last":false,"d":"<base64 raw pty replay chunk>"}
{"t":"term","sid":"<sid>","d":"<base64 pty bytes>"}
{"t":"exit","sid":"<sid>","code":0}
{"t":"input","sid":"<sid>","d":"<base64 bytes>"}
{"t":"control","action":"create","cols":120,"rows":36}
{"t":"control","action":"close","sid":"<sid>"}
```

- `workspace` is the viewer's anchor frame on every connection and lists all current
  sessions. `writable` is a workspace permission, not a per-session permission. The browser
  switches sessions with local tabs or panes and needs no separate switch command.
- `closable` says whether the viewer may close that session independently. Existing panes in
  a Wave share are `false`. `kind` is currently `pty` or `wave`; the viewer treats it as a
  display marker and does not change permissions based on it.
- `session/add`, `session/remove`, `session/error`, and `session/ended` broadcast workspace
  structure or state changes. `session/ended` means the entire workspace has ended.
- `meta` updates a session's size and title. `snapshot` is a replay chunk. `term` is live PTY
  output, and `exit` reports a single session exiting.
- `input` writes raw bytes to the session in `sid`. A writable viewer may also send
  `control`: `create` makes a session, and `close` closes one with `closable=true`. The host
  rejects close requests for its initial terminal, existing Wave panes, or unknown sessions
  and returns `session/error`.

`sid` is an 11-character base64url session identifier generated by the host. The browser
viewer never sends resize. The host PTY size is authoritative, and mobile only scales its
local display. The protocol has no remote resize control, and the host rejects unknown
control actions.

## 4. Read-only and writable workspaces

The relay does not know whether a viewer is read-only or writable. The host enforces it:

- A read-only link has only `out_secret` and cannot derive `input_key`.
- A writable link also contains `in_secret`; `ttybeam` and `ttybeam share` generate this by
  default.
- The host decrypts viewer frames with `input_key` and drops `0x02` frames that fail.
- A read-only viewer receives `workspace`, `meta`, snapshots, and live output for all
  sessions and can switch browser tabs, but cannot type, create, or close sessions.
- A writable viewer can send input to any `sid`, create sessions, and close sessions with
  `closable=true`; tab switching remains local viewer state.
- One workspace allows at most 24 terminal sessions and 8 viewers. The initial TTYBeam
  terminal and existing Wave panes cannot be closed independently by a remote viewer; ending
  the share ends the whole workspace.
- A writable link hands over the host user's permissions in every shared session. The UI must
  warn about this explicitly.

## 5. Directed replay and ordering

Each session keeps at most the latest 2 MiB of raw PTY output in host memory. When a viewer
joins or reconnects:

1. The host sends only that viewer a `workspace` (`0x03`) listing all current sessions.
2. For each session, it sends only that viewer one `meta` (`0x03`).
3. For each session, it sends only that viewer snapshot chunks (`0x03`).
4. Live output continues as `0x01` broadcasts; the encrypted `sid` selects the session.

The workspace list determines tab order, not the order in which each terminal's replay is
sent. A host may send a small terminal's replay before another terminal's large history.
Within each terminal, metadata precedes its replay and chunk indexes remain consecutive.

The host serializes "directed workspace + meta + snapshot" and live broadcast through the
same send lock. The relay preserves WebSocket write order to one target. A new viewer
therefore finishes the directed workspace and all session replay before receiving frames
produced afterward. Other connected viewers do not receive this replay and are not cleared.

Raw byte replay restores most screen state in xterm.js, but it does not promise the complete
internal state of every TUI. Each raw chunk is at most 24 KiB so base64 plus JSON stays below
the relay frame limit. A viewer accepts at most 128 chunks. `seq=0` starts a replay and
`last=true` ends it. An empty replay is
`{"t":"snapshot","sid":"<sid>","seq":0,"last":true,"d":""}`.

## 6. Input chunking

Large pastes and IME text are split on UTF-8 code-point boundaries into `0x02` input frames
with at most 64 KiB of raw bytes per chunk, then sent in order. A multi-byte UTF-8 character
must not be split. Each chunk is encrypted separately and increments the viewer input
sequence separately. Only input frames use this chunking policy. `control` create/close
requests are separate encrypted JSON messages and do not need text-boundary splitting. The
current browser viewer does not send resize control; the host still owns PTY size and reports
it to viewers.

## 7. Security boundary and residual risk

- The relay sees only room IDs, viewer IDs, connection timing, traffic volume, sequence
  numbers, and ciphertext. It cannot see workspace/session JSON, `sid`, or terminal plaintext.
- The relay cannot read or forge AES-GCM-authenticated terminal content. Changing an ID,
  target, sequence, or ciphertext causes the host or viewer to reject the frame.
- `out_secret` and `in_secret` are never placed in a query string, so they stay out of access
  logs.
- A normal browser removes the fragment from the address bar after reading it. A Wave
  embedded pane keeps the full link because Wave writes the URL back into local pane
  configuration. Neither can reliably erase secrets from process memory; JavaScript cannot
  guarantee immediate memory clearing.
- Shares are writable by default. `--read-only` omits the input key and allows viewing only.
- Viewer OSC 52 clipboard writes are blocked.
- A TTYBeam-created terminal replays only output produced after the workspace created its
  PTY; the ring buffer for each session starts when that PTY is created. The attach adapter
  reads the current terminal snapshot when attaching an existing pane, up to 512 KiB by
  default, so the snapshot can contain content printed before the share began.
- The host ends the whole workspace on local `Ctrl-]`, TTL expiry, or when the last terminal
  exits. Exiting the initial terminal ends the share only when no other terminal remains.
  `Ctrl-C` is forwarded normally to the current PTY.
- The global output sequence prevents a viewer connection from replaying an already accepted
  frame. Every connection must start with a `workspace` anchor bound to its current
  `viewer_id`, so a malicious relay cannot inject an older broadcast frame first. Browser
  reconnect retains its accepted high-water mark. The relay still cannot forge or replay an
  accepted sequence, or redirect a directed frame to another viewer.
- TTYBeam creates its own PTYs and shells. The tmux adapter attaches the other panes in the
  current tmux window. The Wave adapter uses local RPC to attach existing terminal panes in
  the current Wave workspace and can create real Wave terminals on browser request. TTYBeam
  cannot attach to an existing terminal inside SSH or another app without a local terminal
  API.
- The relay can still deny service, drop, delay, or reorder messages across WebSockets, and
  can forge control messages. The protocol fails closed on identity or AAD mismatch, but it
  cannot guarantee availability.

## 8. Mature-scheme mapping

- Room and link pairing: informed by tmate, upterm, and sshx.
- Browser terminal: xterm.js plus PTY over WebSocket.
- Relay abstraction: informed by Wave Terminal's narrow data plane rather than exposing an
  entire control plane.
- Workspace reuse: one room reuses one encrypted connection for multiple sessions carrying
  `sid`.
- Permission split: read-only and writable workspaces keep input and session control out of
  a watch-only capability.

TTYBeam does not replace SSH, tmux, or remote desktop. Its main path starts a new terminal
workspace. The tmux adapter can attach the other panes in the current tmux window. The Wave
adapter can also attach existing terminal panes from the current Wave workspace to a browser
and allows the browser to create real Wave terminals. It solves the case where you need to
continue using the same terminal set on another device without sharing the whole desktop.
