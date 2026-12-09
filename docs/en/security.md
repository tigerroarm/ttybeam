# Security model

English | [Chinese](../security.md)

TTYBeam sends an operable terminal workspace to a browser. A writable link is equivalent to
the source user's terminal access on that machine. The project is still in `0.x`, has not had
a third-party security audit, and makes no security response-time commitment.

See the repository's [security policy](../../SECURITY.md) for reporting and supported
versions.

## 1. Components and trust boundaries

| Component | Can see | Does not receive |
| --- | --- | --- |
| TTYBeam, terminal processes, and the Wave bridge on the host | Terminal plaintext, output and input keys, Wave's `WAVETERM_JWT` | Cloud account credentials or the Wave database private key |
| Browser page | Keys in the link, decrypted terminal content, and input capability | Complete relay plaintext or the host's local Wave socket |
| Static viewer site | Page assets, room ID in the path, ordinary HTTP metadata | The part of the URL after `#`; the browser retains it |
| Relay | Room, names, authentication hash, presence, TTL, traffic, and frame sizes | Terminal keys, terminal plaintext, `WAVETERM_JWT` |
| Anyone with the full link | What their browser can decrypt, plus everything the terminal can access | A read-only link has no input key; a writable link controls input and sessions across the workspace |

The host connects outbound to the relay over WSS and does not open an inbound port.

## 2. Keys and frames

Each share creates this material locally on the host:

```text
room_id    = base64url(random 12 bytes)
out_secret = base64url(random 32 bytes)
in_secret  = base64url(random 32 bytes)  # writable shares only
auth       = hex(SHA-256(UTF-8(out_secret)))
```

The authentication hash and HKDF use the base64url text bytes of `out_secret`, not its decoded
form.

```text
output_key = HKDF-SHA256(
  ikm  = out_secret,
  salt = room_id,
  info = "ttybeam/v1/output"
)

input_key = HKDF-SHA256(
  ikm  = in_secret,
  salt = room_id,
  info = "ttybeam/v1/input"
)
```

Terminal frames use AES-256-GCM. The relay handles frame types and the routing fields that
must remain visible:

```text
0x01  host -> all viewers: type | seq | nonce | ciphertext + tag
0x02  viewer -> host:      type | viewer_id | seq | nonce | ciphertext + tag
0x03  host -> one viewer:  type | target_viewer_id | seq | nonce | ciphertext + tag
```

The AAD binds the protocol version, room ID, direction, and sequence. Directed frames also
bind the browser connection identity:

```text
ttybeam/v1/<room_id>/output/<seq>
ttybeam/v1/<room_id>/direct/<target_viewer_id>/<seq>
ttybeam/v1/<room_id>/input/<viewer_id>/<seq>
```

The host records the last accepted input sequence for each browser connection and rejects
duplicate, replayed, regressed, or unknown identities. The browser rejects output sequences it
has already accepted. The first valid message on a new connection must be a `workspace` frame
directed to that connection. The relay has no keys, cannot decrypt terminal frames, and
cannot redirect an old frame to another connection and keep it authenticated.

## 3. Secrets in the link

Link formats:

```text
https://viewer.example.com/t/<room_id>#k=<out_secret>
https://viewer.example.com/t/<room_id>#k=<out_secret>&i=<in_secret>
```

A browser does not send the part after `#` to the static site server. A normal browser viewer
reads the secrets locally and uses `history.replaceState` to remove the fragment from the
address bar. Reloading then requires the original link from the host.

A Wave web pane created by `wave join` keeps the full URL because Wave writes the current URL
back into its local pane configuration. That pane is a credential even though its navigation
chrome is hidden.

The secrets can still appear in browser history, page memory, proxy tooling, screen capture,
and copied text. Malicious page code or a browser extension can also read them.

The full link is the bearer credential:

- a read-only link can watch every terminal but cannot type, create, or close terminals;
- a writable link can operate every terminal;
- there are no accounts, per-person roles, or per-terminal permissions;
- revoking one viewer requires ending the whole share.

`ttybeam wave join` writes the full link, including the fragment, into Wave's local pane
configuration. Protect that pane and any Wave backups like a password.

## 4. Read-only and writable

Permissions are enforced on the host:

- a read-only link contains only the output secret, and the host does not generate an input
  secret;
- a writable link contains both output and input secrets;
- the relay does not decide whether a viewer is read-only; it routes frames by direction;
- a writable viewer can send input to any attached terminal, create terminals, and close
  terminals created by the share.

One workspace exposes at most 24 terminals and 8 browser connections. The initial terminal
and existing Wave panes cannot be closed remotely. New terminals carry a `closable`
marker, can be closed by a viewer, and are removed when the share ends.

A writable link acts as the host user. The remote person can read files and environment
variables available to that user, reach network resources and credentials, and modify
anything the user can modify. Local sudo policy, file permissions, and network policy still
limit the impact.

## 5. Wave adapter risks

Wave injects `WAVETERM_JWT` into terminal processes. TTYBeam uses it to reach the local Wave
socket and:

- enumerate terminal panes in the current workspace;
- read terminal snapshots;
- subscribe to terminal output;
- write terminal input;
- create panes for new-terminal requests;
- delete panes created by the share;
- create the web pane used by `wave join`.

TTYBeam does not read the Wave database private key and does not put the JWT in relay
messages or page scripts. The token remains in the source Wave process, the TTYBeam process,
and the local socket connection.

A writable share exposes real Wave terminals. Their environment usually contains
`WAVETERM_JWT`, and the remote user can run `env`, `printenv`, or another command to print it.
The token then travels through the encrypted terminal stream and appears in the viewer.
A writable Wave share therefore hands over operational access to the local Wave session,
which is a broader risk than handing over a fresh empty terminal.

A read-only Wave share removes input risk, but output can still contain tokens, command
results, and environment values printed by startup scripts.

Wave RPC is an internal interface. The bridge is tested against Wave 0.14.5 and makes no
future-version compatibility promise.

## 6. Relay metadata

The relay application processes:

- room ID;
- display names for the host and browser connections;
- host and viewer roles;
- authentication hash;
- TTL, connection and disconnect times, and connection counts;
- frame direction, count, and size;
- protocol errors and presence events.

This control data is not inside the terminal end-to-end encryption. Cloudflare can also
record IP addresses, edge locations, requests, and trace information. A deployment owner can
change logging and observability settings in Cloudflare, but the platform may still retain
this data.

The relay cannot read terminal plaintext, but it knows that a room is active. TTYBeam does not
provide anonymity or hide network location.

## 7. Replay and secrets in output

Normal terminal workspace:

- the host replays output from terminals it started;
- each terminal keeps at most the latest 2 MiB of raw bytes;
- output printed after the share starts but before a browser joins can still appear.

Wave adapter:

- attaching an existing pane reads its current snapshot, up to 512 KiB by default;
- the snapshot can contain output, tokens, or other content printed before the share began;
- new browsers and reconnecting pages receive the replay buffer;
- xterm.js keeps up to 5000 visible scrollback lines in the page.

Use a smaller `--snapshot-size` when a Wave snapshot may contain old secrets. It does not
clear files in the terminal or remove content already printed there.

TUI and full-screen programs receive raw terminal bytes on reconnect, not their internal
application state, undrawn regions, or lost keystrokes.

## 8. Threat model

| Risk | Existing protection | Residual risk |
| --- | --- | --- |
| Passive network observer | WSS/TLS, plus AES-256-GCM on terminal frames | Connection timing, traffic volume, and network location remain visible |
| Malicious or compromised relay | No terminal keys; sequences and directed frames bind viewer identity | Can deny service, delay, or drop frames, and can observe metadata |
| Holder of a read-only link | No input key | Can see and forward all terminal output |
| Holder of a writable link | Input key required | Equivalent to that user's terminal access on the host |
| Writable Wave viewer | Relay and page scripts do not directly receive the JWT | Can print the JWT from a real Wave terminal and affect the local Wave session |
| Modified viewer page | A normally configured static server never receives the fragment | Page scripts, supply-chain changes, or extensions can read secrets |
| Compromised host or browser device | Ordinary network protection outside the endpoints | Terminal plaintext and keys live in endpoint memory |
| Malicious terminal output | Parsed by xterm.js; OSC 52 clipboard writes are blocked | Other ANSI and OSC behavior is not sanitized |
| Scanning or brute force | 96 bits of room randomness and 256 bits of key randomness | The relay has no accounts or application-layer rate limiting and can still be overwhelmed |

### Out of scope

- a person who already controls the host or browser device;
- a terminal program that deliberately prints a secret;
- a writable collaborator abusing terminal permissions;
- anonymity or traffic-analysis resistance;
- durable audit, compliance retention, or multi-tenant accounts;
- regional reachability and availability of the public relay.

## 9. Operating guidance

- Send a writable link only to someone who needs terminal control.
- In the Wave adapter, use `--exclude` to omit sensitive panes or use `--read-only`.
- Use a short TTL. The 30-minute default is enough for most troubleshooting.
- Treat the full link as a password. Keep it out of public issues, CI logs, and screenshots.
- If a Wave snapshot may contain old secrets, reduce `--snapshot-size` or share a clean
  terminal instead.
- A normal shutdown removes Wave panes created by the share. Existing Wave panes stay open.
- If a secret has already appeared in terminal output, end the share and rotate the
  credential.
- For self-hosting, use a trusted viewer build, correct TLS/WSS configuration, and review
  platform logging and observability settings.

## 10. Report a vulnerability

Do not disclose a working vulnerability, real share link, key, or production terminal output
in a public issue.

Private reporting:

<https://github.com/tigerroarm/ttybeam/security/advisories/new>

Include the affected version or commit, minimal reproduction, impact, and sanitized logs or
screenshots.
