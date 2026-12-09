import { defineConfig } from "vite";
import { siteConfig } from "./site-config";

function viewerRouteFallback() {
  return {
    name: "ttybeam-viewer-route-fallback",
    configureServer(server: { middlewares: { use: (handler: ViewerMiddleware) => void } }) {
      installMiddleware(server);
    },
    configurePreviewServer(server: { middlewares: { use: (handler: ViewerMiddleware) => void } }) {
      installMiddleware(server);
    },
  };
}

type ViewerMiddleware = (
  request: { url?: string },
  response: unknown,
  next: () => void,
) => void;

function installMiddleware(server: {
  middlewares: { use: (handler: ViewerMiddleware) => void };
}): void {
  server.middlewares.use((request, _response, next) => {
    const rawUrl = request.url ?? "/";
    const url = new URL(rawUrl, "http://localhost");
    if (/^\/t\/[^/]+\/?$/.test(url.pathname) && url.pathname !== "/t/index.html") {
      request.url = `/t/index.html${url.search}`;
    }
    next();
  });
}

const contentTokens: Record<string, string> = {
  "{{SITE_URL}}": siteConfig.domain,
  "{{GITHUB_REPO}}": siteConfig.githubRepo,
  "{{README}}": siteConfig.readme,
  "{{DOCS_QUICKSTART}}": siteConfig.docs.quickstart,
  "{{DOCS_SECURITY}}": siteConfig.docs.security,
  "{{DOCS_SELF_HOSTING}}": siteConfig.docs.selfHosting,
  "{{DOCS_FAQ}}": siteConfig.docs.faq,
  "{{DOCS_WAVE}}": siteConfig.docs.wave,
  "{{DOCS_ZH_QUICKSTART}}": siteConfig.docsZh.quickstart,
  "{{DOCS_ZH_SECURITY}}": siteConfig.docsZh.security,
  "{{DOCS_ZH_SELF_HOSTING}}": siteConfig.docsZh.selfHosting,
  "{{DOCS_ZH_FAQ}}": siteConfig.docsZh.faq,
  "{{DOCS_ZH_WAVE}}": siteConfig.docsZh.wave,
  "{{LICENSE}}": `${siteConfig.githubRepo}/blob/main/LICENSE`,
  "{{BREW_INSTALL}}": siteConfig.commands.brewInstall,
  "{{CURL_INSTALL}}": siteConfig.commands.curlInstall,
  "{{SHARE}}": siteConfig.commands.share,
  "{{ZSH}}": siteConfig.commands.zsh,
  "{{ATTACH}}": siteConfig.commands.attach,
  "{{WAVE_SHARE}}": siteConfig.commands.waveShare,
  "{{WAVE_JOIN}}": siteConfig.commands.waveJoin,
};

function escapeHtml(value: string): string {
  return value
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

export default defineConfig({
  plugins: [
    viewerRouteFallback(),
    {
      name: "ttybeam-content-tokens",
      transformIndexHtml(html) {
        return Object.entries(contentTokens).reduce(
          (result, [token, value]) => result.replaceAll(token, escapeHtml(value)),
          html,
        );
      },
    },
  ],
  build: {
    target: "es2022",
    rollupOptions: {
      input: {
        main: "index.html",
        viewer: "t/index.html",
        zh: "zh/index.html",
      },
    },
  },
  server: {
    host: true,
  },
});
