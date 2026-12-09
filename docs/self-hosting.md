# 自托管

[English](en/self-hosting.md) | 简体中文

TTYBeam 由两部分组成：

- **中继（relay）**：Cloudflare Worker 加 Durable Object，负责房间、在线状态、TTL 和密文转发；
- **浏览器站点（viewer）**：纯静态站点，在浏览器里解密终端数据，用 xterm.js 显示终端。

命令行工具跑在自己的 macOS、Linux 或 WSL 主机上。仓库只提供 Cloudflare Workers 版中继；换成其他运行时，需要实现同一份 [PROTOCOL.zh-CN.md](../PROTOCOL.zh-CN.md) v1 数据面。

自托管适合需要自己的域名、日志策略、网络入口或 Cloudflare 账号的团队。它不会自动解决中国大陆可达性、合规接入或可用性问题。

## 1. 准备

- Cloudflare 账号；
- Node.js `>=22.12` 和 npm；
- 可选的 Cloudflare 自定义域名；
- 中继和浏览器站点各自的部署项目；
- HTTPS 浏览器页面必须连接 `wss://` 中继。

## 2. 部署中继

```sh
git clone https://github.com/tigerroarm/ttybeam.git
cd ttybeam/relay
npm ci
npm run check
npx wrangler@4.171.0 login
npm run deploy
```

`npm run check` 会运行 TypeScript 检查、中继测试和 `wrangler deploy --dry-run`。

部署后检查健康接口：

```sh
curl -fsS https://ttybeam-relay.<account-subdomain>.workers.dev/healthz
```

返回内容应类似：

```json
{"ok":true,"service":"ttybeam-relay","version":"0.2.0","protocol":1}
```

## 3. 使用自定义域名

仓库默认启用 `workers_dev: true`，没有绑定维护者专属域名。需要自己的入口时，在 `relay/wrangler.jsonc` 里添加路由：

```jsonc
"workers_dev": false,
"routes": [
  { "pattern": "relay.example.com", "custom_domain": true }
]
```

重新部署并验证：

```sh
cd relay
npm run check
npm run deploy
curl -fsS https://relay.example.com/healthz
```

如果域名前面还有 TLS 检查、代理或访问策略，要确认 WebSocket upgrade 能正常通过。

## 4. 配置浏览器站点

浏览器站点读取 `site/public/config.js` 里的运行时地址：

```js
window.TTYBEAM_RELAY = "wss://relay.example.com/ws";
```

构建：

```sh
cd site
npm ci
npm run check
npm run build
```

产物在 `site/dist`。仓库里的 `_redirects` 和 `404.html` 会处理 `/t/<room>` 路由，部署时要上传整个 `dist`。

部署到 Cloudflare Pages：

```sh
npx wrangler@4.171.0 pages project create ttybeam-viewer
npx wrangler@4.171.0 pages deploy dist --project-name ttybeam-viewer
```

项目名和自定义域名按自己的环境替换。最后确认：

- `https://viewer.example.com` 能加载浏览器站点；
- `config.js` 指向自己的中继；
- 主机和打开页面的设备都能访问这个中继，WSS 能建立连接。

如果 fork 改了默认链接，还要更新 `site/site-config.ts` 里的 `domain` 和 `githubRepo`。

## 5. 让命令行工具使用自己的入口

```sh
export TTYBEAM_RELAY="wss://relay.example.com/ws"
export TTYBEAM_VIEWER="https://viewer.example.com"

ttybeam
ttybeam wave share
```

只临时覆盖：

```sh
ttybeam share --relay wss://relay.example.com/ws
ttybeam wave share --relay wss://relay.example.com/ws
```

目前没有 `--viewer` 参数，浏览器站点基址使用 `TTYBEAM_VIEWER`。命令行工具和浏览器站点必须指向同一个中继；任意一端仍用公共地址，都会导致房间找不到或连接失败。

部署后建议分别验证：

1. 默认可写分享能连接；
2. `--read-only` 只能观看；
3. 浏览器新建终端；
4. 两个浏览器同时输入；
5. Wave 模式下 `ttybeam wave share` 能接入现有面板；
6. `ttybeam wave join` 能在另一个 Wave 里打开 Web 面板。

## 6. Tailscale

TTYBeam 没有内置 Tailscale 开关，也不会把 Tailscale 身份映射成 TTYBeam 用户。可以把中继放在 tailnet 内，让主机和打开页面的设备都通过这个地址访问。

在一台 tailnet 机器上启动本地中继：

```sh
cd relay
npm ci
npm run dev -- --local --port 8787
```

另开一个终端发布到 tailnet：

```sh
tailscale serve --bg 8787
tailscale serve status
```

Tailscale 会给出类似 `https://relay-host.tailnet-name.ts.net` 的地址。先验证：

```sh
curl -fsS https://relay-host.tailnet-name.ts.net/healthz
```

浏览器站点配置：

```js
window.TTYBEAM_RELAY = "wss://relay-host.tailnet-name.ts.net/ws";
```

主机使用：

```sh
TTYBEAM_RELAY=wss://relay-host.tailnet-name.ts.net/ws \
TTYBEAM_VIEWER=https://viewer.example.com \
ttybeam wave share
```

打开页面的设备必须能访问这个中继。`wrangler dev` 适合内部测试；生产环境要自己维护进程、TLS、监控和 Tailscale 访问策略。

## 7. 本地开发

终端 A：

```sh
cd relay
npm ci
npm run dev -- --local --port 8787
```

健康检查：

```sh
curl -fsS http://127.0.0.1:8787/healthz
```

终端 B。先修改 `site/public/config.js`：

```js
window.TTYBEAM_RELAY = "ws://127.0.0.1:8787/ws";
```

然后启动浏览器站点：

```sh
cd site
npm ci
npm run dev
```

Vite 会打印实际访问端口。

终端 C：

```sh
TTYBEAM_RELAY=ws://127.0.0.1:8787/ws \
TTYBEAM_VIEWER=http://127.0.0.1:5173 \
go run ./cmd/ttybeam share
```

Wave 模式把最后一行换成：

```sh
TTYBEAM_RELAY=ws://127.0.0.1:8787/ws \
TTYBEAM_VIEWER=http://127.0.0.1:5173 \
go run ./cmd/ttybeam wave share
```

本地配置和真实域名不要提交到公开仓库。

## 8. 配置项

| 位置 | 名称 | 作用 |
| --- | --- | --- |
| 主机命令行 | `TTYBEAM_RELAY` | 中继 WebSocket 基址 |
| 主机命令行 | `TTYBEAM_VIEWER` | 生成链接使用的浏览器站点基址 |
| 主机命令行 | `--relay <url>` | 覆盖 `TTYBEAM_RELAY` |
| 主机命令行 | `--read-only` | 只允许观看 |
| 主机命令行 | `--ttl <时长>` | 默认 30 分钟，最大 2 小时 |
| 主机命令行 | `--name <名称>` | 中继里显示的主机名称 |
| Wave 分享 | `--workspace <id>` | 指定 Wave 工作区 |
| Wave 分享 | `--exclude <id>` | 排除某个 Wave 面板，可重复 |
| Wave 分享 | `--snapshot-size <bytes>` | 限制每个 Wave 面板的初始快照 |
| 浏览器站点 | `window.TTYBEAM_RELAY` | 页面连接的中继，优先级最高 |
| 站点构建 | `VITE_RELAY_URL` | 页面值留空时的构建期后备地址 |
| 中继 | `relay/wrangler.jsonc` | Worker、Durable Object、SQLite、路由和可观测性 |
| 安装脚本 | `TTYBEAM_VERSION` | 固定 Release 版本 |
| 安装脚本 | `TTYBEAM_INSTALL_DIR` | 安装目录，默认 `~/.local/bin` |

## 9. 容量和安全

一个房间对应一个工作区。工作区最多 24 个终端，中继同时最多接受 8 个浏览器连接。终端上限由主机执行，浏览器连接上限由中继执行。

自托管不会自动放宽这些限制。要提高上限，需要同时修改主机、页面和中继，并重新评估带宽、CPU、加密和浏览器内存开销。

分享默认可写，`--read-only` 只取消输入和会话控制。即使只读，终端输出仍可能包含密钥。

自托管不能消除以下风险：

- 浏览器站点被篡改后读取 URL 里的密钥；
- 可写 Wave 终端读取并打印 `WAVETERM_JWT`；
- Cloudflare 或反向代理记录网络和请求元数据；
- 公共 DNS、TLS 和地区网络问题；
- 恶意终端输出和终端命令。

更多细节见 [安全说明](security.md) 和 [PROTOCOL.zh-CN.md](../PROTOCOL.zh-CN.md)。
