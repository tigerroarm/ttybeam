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
  "{{LICENSE}}": `${siteConfig.githubRepo}/blob/main/LICENSE`,
  "{{BREW_INSTALL}}": siteConfig.commands.brewInstall,
  "{{CURL_INSTALL}}": siteConfig.commands.curlInstall,
  "{{SHARE}}": siteConfig.commands.share,
  "{{SHARE_WRITABLE}}": siteConfig.commands.shareWritable,
};

export default defineConfig({
  plugins: [
    viewerRouteFallback(),
    {
      name: "ttybeam-content-tokens",
      transformIndexHtml(html) {
        return Object.entries(contentTokens).reduce(
          (result, [token, value]) => result.replaceAll(token, value),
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
