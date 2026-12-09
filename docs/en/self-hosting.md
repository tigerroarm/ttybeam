# Self-hosting

English | [Chinese](../self-hosting.md)

TTYBeam has two deployable parts:

- **relay**: a Cloudflare Worker with a Durable Object that tracks rooms, presence, TTL, and
  forwards ciphertext;
- **viewer**: a static site that decrypts terminal data in the browser and renders it with
  xterm.js.

The command-line tool runs on your macOS, Linux, or WSL host. The repository provides the
Cloudflare Workers relay. Another runtime must implement the same
[v1 protocol](../../PROTOCOL.md).

Self-hosting is for teams that need their own domain, logging policy, network entry point,
or Cloudflare account. It does not by itself solve reachability from mainland China,
compliance requirements, or availability.

## 1. Requirements

- a Cloudflare account;
- Node.js `>=22.12` and npm;
- an optional custom domain;
- separate deployments for the relay and viewer;
- an HTTPS viewer must connect to a `wss://` relay.

## 2. Deploy the relay

```sh
git clone https://github.com/tigerroarm/ttybeam.git
cd ttybeam/relay
npm ci
npm run check
npx wrangler@4.171.0 login
npm run deploy
```

`npm run check` runs TypeScript checks, relay tests, and `wrangler deploy --dry-run`.

Check the health endpoint:

```sh
curl -fsS https://ttybeam-relay.<account-subdomain>.workers.dev/healthz
```

The response should look like:

```json
{"ok":true,"service":"ttybeam-relay","version":"0.2.0","protocol":1}
```

## 3. Use a custom domain

The repository enables `workers_dev: true` by default and binds no maintainer-specific
domain. To use your own hostname, add a route in `relay/wrangler.jsonc`:

```jsonc
"workers_dev": false,
"routes": [
  { "pattern": "relay.example.com", "custom_domain": true }
]
```

Redeploy and verify:

```sh
cd relay
npm run check
npm run deploy
curl -fsS https://relay.example.com/healthz
```

If a TLS check, proxy, or access policy sits in front of the domain, confirm that WebSocket
upgrades pass through it.

## 4. Configure the viewer

The viewer reads its runtime relay from `site/public/config.js`:

```js
window.TTYBEAM_RELAY = "wss://relay.example.com/ws";
```

Build the static site:

```sh
cd site
npm ci
npm run check
npm run build
```

The output is in `site/dist`. The repository's `_redirects` and `404.html` handle
`/t/<room>` routes, so deploy the entire directory.

Deploy to Cloudflare Pages:

```sh
npx wrangler@4.171.0 pages project create ttybeam-viewer
npx wrangler@4.171.0 pages deploy dist --project-name ttybeam-viewer
```

Replace the project name and custom domain for your environment. Verify:

- `https://viewer.example.com` loads the viewer;
- `config.js` points to your relay;
- the host and the device opening the viewer can both reach the relay over WSS.

If a fork changes the public URLs, also update `domain` and `githubRepo` in
`site/site-config.ts`.

## 5. Point the CLI at your deployment

```sh
export TTYBEAM_RELAY="wss://relay.example.com/ws"
export TTYBEAM_VIEWER="https://viewer.example.com"

ttybeam
ttybeam wave share
```

Override only one run:

```sh
ttybeam share --relay wss://relay.example.com/ws
ttybeam wave share --relay wss://relay.example.com/ws
```

There is no `--viewer` flag. The viewer base URL comes from `TTYBEAM_VIEWER`. The CLI and
viewer must use the same relay; mixing the public and private relay causes a missing room or
connection failure.

After deployment, test:

1. a writable share connects;
2. `--read-only` cannot type;
3. a writable viewer creates a terminal;
4. two browsers stay in sync;
5. `ttybeam wave share` attaches existing Wave panes;
6. `ttybeam wave join` opens the viewer in another Wave window.

## 6. Tailscale

TTYBeam has no built-in Tailscale switch and does not map Tailscale identities to TTYBeam
users. You can run the relay inside a tailnet and let the host and viewer reach it there.

Start a local relay on a tailnet machine:

```sh
cd relay
npm ci
npm run dev -- --local --port 8787
```

Publish it through Tailscale:

```sh
tailscale serve --bg 8787
tailscale serve status
```

Tailscale prints an address similar to
`https://relay-host.tailnet-name.ts.net`. Verify it:

```sh
curl -fsS https://relay-host.tailnet-name.ts.net/healthz
```

Configure the viewer:

```js
window.TTYBEAM_RELAY = "wss://relay-host.tailnet-name.ts.net/ws";
```

Configure the host:

```sh
TTYBEAM_RELAY=wss://relay-host.tailnet-name.ts.net/ws \
TTYBEAM_VIEWER=https://viewer.example.com \
ttybeam wave share
```

The device opening the viewer must be able to reach the relay. `wrangler dev` is suitable for
internal testing. A production deployment still needs process management, TLS, monitoring,
and Tailscale access policy.

## 7. Local development

Terminal A:

```sh
cd relay
npm ci
npm run dev -- --local --port 8787
```

Health check:

```sh
curl -fsS http://127.0.0.1:8787/healthz
```

Terminal B. Point the viewer at the local relay:

```js
window.TTYBEAM_RELAY = "ws://127.0.0.1:8787/ws";
```

Then start the static site:

```sh
cd site
npm ci
npm run dev
```

Vite prints the actual port.

Terminal C:

```sh
TTYBEAM_RELAY=ws://127.0.0.1:8787/ws \
TTYBEAM_VIEWER=http://127.0.0.1:5173 \
go run ./cmd/ttybeam share
```

For Wave mode, replace the last line with:

```sh
TTYBEAM_RELAY=ws://127.0.0.1:8787/ws \
TTYBEAM_VIEWER=http://127.0.0.1:5173 \
go run ./cmd/ttybeam wave share
```

Do not commit local configuration or real domains to a public repository.

## 8. Configuration reference

| Location | Name | Purpose |
| --- | --- | --- |
| Host CLI | `TTYBEAM_RELAY` | Relay WebSocket base URL |
| Host CLI | `TTYBEAM_VIEWER` | Viewer base URL used in generated links |
| Host CLI | `--relay <url>` | Overrides `TTYBEAM_RELAY` |
| Host CLI | `--read-only` | Blocks input and workspace changes |
| Host CLI | `--ttl <duration>` | Default 30 minutes; maximum two hours |
| Host CLI | `--name <name>` | Host name shown by the relay |
| Wave share | `--workspace <id>` | Select a Wave workspace |
| Wave share | `--exclude <id>` | Omit a Wave pane; repeatable |
| Wave share | `--snapshot-size <bytes>` | Limit each initial Wave snapshot |
| Viewer | `window.TTYBEAM_RELAY` | Runtime relay URL; highest priority |
| Site build | `VITE_RELAY_URL` | Build-time fallback when the runtime value is empty |
| Relay | `relay/wrangler.jsonc` | Worker, Durable Object, SQLite, routes, and observability |
| Installer | `TTYBEAM_VERSION` | Pin a release version |
| Installer | `TTYBEAM_INSTALL_DIR` | Install directory; defaults to `~/.local/bin` |

## 9. Capacity and security

One room is one workspace. A workspace exposes at most 24 terminals, and the relay accepts at
most 8 browser connections. The host enforces the terminal limit; the relay enforces the
connection limit.

Self-hosting does not raise these limits. Changing them requires coordinated changes to the
host, viewer, and relay, plus a new review of bandwidth, CPU, encryption, and browser memory.

Shares are writable by default. `--read-only` removes input and workspace controls, but
terminal output can still contain secrets.

Self-hosting does not remove these risks:

- a modified viewer reading keys from the URL;
- a writable Wave terminal printing `WAVETERM_JWT`;
- Cloudflare or a reverse proxy logging network and request metadata;
- public DNS, TLS, and regional network failures;
- malicious terminal output and commands.

See [Security](security.md) and [PROTOCOL.md](../../PROTOCOL.md) for details.
