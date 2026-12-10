# Workspace reliability and performance

Run `scripts/benchmark-workspace.mjs` before changing the viewer recovery or output path. This test starts the built Go CLI with a real PTY, starts the bundled relay in a local Workers runtime, and opens the built site in Chromium. It only uses loopback and a disposable input fixture. No public deployment, Wave credentials, or users' terminals are involved.

## What changed

- **Connection policy:** A live WebSocket at the relay is not yet a usable workspace. The viewer only reports “connected” and enables authorized operations after the authenticated workspace arrives. Both the relay and workspace handshakes have deadlines. A short network drop gets one rapid, jittered retry before exponential backoff. A resumed workspace restores the last selected terminal if it still exists.
- **Output path:** Xterm writes stay ordered; a small module coalesces terminal bytes and waits when its queue passes a high watermark. A snapshot flushes before the viewer reports replay complete. This avoids pausing network-frame processing on every xterm callback without changing the V1 wire format, keys, or relay routing. It is a browser-side bound on bytes queued to xterm, not end-to-end WebSocket backpressure.
- **First use:** The command distinguishes the collaborative control link from the separate read-only link, labels the QR code with its permission, and tells the receiver to open it in a browser. Refreshing deliberately forgets the key; the same-origin viewer can accept the original link through an in-page recovery field without storing it or sending it in an HTTP request. Terminal metadata cannot upgrade permissions after a read-only workspace acknowledgement.
- **References:** [xterm.js flow control](https://xtermjs.org/docs/guides/flowcontrol/) describes why waiting on every write callback is costly and documents watermarks. [ttyd](https://github.com/tsl0922/ttyd) is a useful reference for low-friction browser terminal access, and [GoTTY](https://github.com/yudai/gotty) for reconnect behavior. TTYBeam retains its own relay, workspace, and end-to-end encryption semantics; no competitor throughput claim is made.

## Local measurements

Three runs per build with 5 reconnects and 5 input round trips per run; median of the three results (each run uses its own session). Headless Chromium 158 on the same Linux cloud host, local PTY/Worker/static viewer, with a 639,000-byte synthetic burst before PTY newline translation. Both builds use V1 and the same workload. Wall-clock times include terminal rendering and Playwright observation.

| Journey | Main (`1bff8bd`) | Candidate |
| --- | ---: | ---: |
| View the first marker | 213 ms | 264 ms |
| Type a line and see the response | 62 ms | 55 ms |
| See the end of the 639,000-byte burst | 871 ms | 183 ms |
| Recover connection and see the end of the replay | 3,325 ms | 402 ms |

The cold-open samples vary; this change does not show a repeatable improvement there. The reconnect result is for forced loss of the viewer transport while the host remains alive; it does not apply to host failure, WAN congestion, or restoring arbitrary full-screen applications. Desktop and iPhone-profile flows were exercised in Chromium; native Safari/Firefox/Edge and live Wave desktop validation are separate requirements.

## Reproduce

Install Go and Node as specified in the project README. Use Playwright with a Chromium it supports:

```sh
make build
(cd site && npm ci && npm run build)
(cd relay && npm ci)
pw_tmp="$(mktemp -d)"
npm install --prefix "$pw_tmp" --no-save playwright@1.65.2
"$pw_tmp/node_modules/.bin/playwright" install chromium
TTYBEAM_PLAYWRIGHT="$pw_tmp/node_modules/playwright/index.mjs" \
  TTYBEAM_REQUIRE_PASTE=1 node scripts/benchmark-workspace.mjs
```

Set `CHROMIUM_EXECUTABLE` if using a preinstalled Chromium instead. Use `TTYBEAM_REQUIRE_PASTE=0` when running the same timed journey on an older baseline that lacks paste recovery. Do not publish the fixture's private links, browser traces, or terminal contents from a real user session.

The browser journey can run with `TTYBEAM_BROWSER=chromium|firefox|webkit` after installing that engine in Playwright. Set `TTYBEAM_LINK_PROFILE=weak` to shape the viewer-to-relay connection at 60 ms one-way latency and 512 KiB/s each way. This is a controlled network model, not a real WAN or a packet-loss test. CI runs the three normal profiles plus Chromium on the shaped link.

### Profile input-to-echo latency

Set `TTYBEAM_ECHO_PROBE=1` to measure 24 final Enter keystrokes after preparing a fixture command. This browser-side probe reports event-to-send, round trip to the first reply frame (including the relay and PTY), decryption, and when the fixture response reaches the terminal DOM. It sends no diagnostic data, records no frame payload or share key, and is not equivalent to a camera measuring display latency.

On loopback Chromium, across three alternating pairs, the current code's median key-to-DOM latency was 23.3 ms. The middle run medians were 6.6 ms from send to receive and 16.4 ms from decryption to the terminal DOM. On one shaped-link run, those stages were 124.9 ms and 14.1 ms, with 140 ms end to end. The WebCrypto stages were each at most 0.2 ms at the 95th percentile in the current-build samples. The 55 ms older number measures typing the whole command, not a single Enter keystroke.

An idle-write fast path was tried separately. It did not improve the median reliably (23.3 ms current, 23.8 ms candidate), so the production queue was left unchanged. Do not replace asynchronous xterm rendering with synchronous writes based on this test.

### Reconnect with more than one terminal

Use `TTYBEAM_REPLAY_PROBE=1` with `TTYBEAM_REQUIRE_PASTE=1` to measure what arrives before the selected terminal's history marker. The V1 host now gives a bounded fast path to short replays behind a large history: it can move at most 24 KiB of raw history ahead. It does not change tab order, keys, directed delivery, per-terminal chunk order, or the amount of history retained. Live output still follows the entire directed replay.

On the same 60 ms one-way, 512 KiB/s link, two runs per build with a long-history first terminal and a short-history second terminal: the selected short terminal reached its marker in 2.07–2.09 s before and 0.79–0.80 s after. Before the marker the browser received 886,852 encrypted binary payload bytes before, versus 174,562–207,453 after. Full replay remained 886,852 bytes in both builds. Selecting the long terminal still took about 2.1 s, and a single terminal retained the original order. This tests a controlled two-terminal workload, not a reduction in bandwidth or a result for every tab selection.
