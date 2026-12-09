import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { dirname, join, relative, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";
import { marked } from "marked";

const siteRoot = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const repoRoot = resolve(siteRoot, "..");
const outputRoot = join(siteRoot, "public", "docs");

const documents = [
  {
    source: "docs/en/quickstart.md",
    route: "docs/en/quickstart",
    lang: "en",
    label: "Quickstart",
  },
  {
    source: "docs/en/wave.md",
    route: "docs/en/wave",
    lang: "en",
    label: "Existing terminals: Wave",
  },
  {
    source: "docs/en/security.md",
    route: "docs/en/security",
    lang: "en",
    label: "Security model",
  },
  {
    source: "docs/en/self-hosting.md",
    route: "docs/en/self-hosting",
    lang: "en",
    label: "Self-hosting",
  },
  {
    source: "docs/en/faq.md",
    route: "docs/en/faq",
    lang: "en",
    label: "FAQ",
  },
  {
    source: "SECURITY.md",
    route: "docs/en/security-policy",
    lang: "en",
    label: "Security policy",
  },
  {
    source: "PROTOCOL.md",
    route: "docs/en/protocol",
    lang: "en",
    label: "Wire protocol v1",
  },
  {
    source: "docs/quickstart.md",
    route: "docs/quickstart",
    lang: "zh-CN",
    label: "快速开始",
  },
  {
    source: "docs/wave.md",
    route: "docs/wave",
    lang: "zh-CN",
    label: "已有终端：Wave",
  },
  {
    source: "docs/security.md",
    route: "docs/security",
    lang: "zh-CN",
    label: "安全说明",
  },
  {
    source: "docs/self-hosting.md",
    route: "docs/self-hosting",
    lang: "zh-CN",
    label: "自托管",
  },
  {
    source: "docs/faq.md",
    route: "docs/faq",
    lang: "zh-CN",
    label: "常见问题",
  },
  {
    source: "SECURITY.zh-CN.md",
    route: "docs/security-policy",
    lang: "zh-CN",
    label: "安全策略",
  },
  {
    source: "PROTOCOL.zh-CN.md",
    route: "docs/protocol",
    lang: "zh-CN",
    label: "Wire protocol v1",
  },
];

const bySource = new Map(documents.map((document) => [document.source, document]));

function escapeHtml(value) {
  return value
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

function counterpartRoute(document) {
  const counterpartSource =
    document.lang === "en"
      ? document.source
          .replace(/^docs\/en\//, "docs/")
          .replace(/^SECURITY\.md$/, "SECURITY.zh-CN.md")
          .replace(/^PROTOCOL\.md$/, "PROTOCOL.zh-CN.md")
      : document.source
          .replace(/^docs\//, "docs/en/")
          .replace(/^SECURITY\.zh-CN\.md$/, "SECURITY.md")
          .replace(/^PROTOCOL\.zh-CN\.md$/, "PROTOCOL.md");
  return bySource.get(counterpartSource)?.route;
}

function rewriteLinkTarget(target, source) {
  const trimmed = target.trim();
  if (
    !trimmed ||
    trimmed.startsWith("#") ||
    /^[a-z][a-z0-9+.-]*:/i.test(trimmed)
  ) {
    return target;
  }
  const unwrapped = trimmed.replace(/^<|>$/g, "");
  const [pathPart, fragment = ""] = unwrapped.split("#", 2);
  const [cleanPath, query = ""] = pathPart.split("?", 2);
  if (!cleanPath) {
    return target;
  }
  const resolved = resolve(repoRoot, dirname(source), decodeURIComponent(cleanPath));
  const repoPath = relative(repoRoot, resolved).split(sep).join("/");
  const document = bySource.get(repoPath);
  if (document) {
    const suffix = `${query ? `?${query}` : ""}${fragment ? `#${fragment}` : ""}`;
    return `/${document.route}/${suffix}`;
  }
  if (repoPath.startsWith("../") || repoPath.startsWith("docs/") || repoPath === "LICENSE") {
    return `https://github.com/tigerroarm/ttybeam/blob/main/${repoPath}`;
  }
  return target;
}

function rewriteMarkdownLinks(markdown, source) {
  return markdown.replace(
    /(!?\[[^\]]*\]\()([^)]+)(\))/g,
    (_match, open, target, close) =>
      `${open}${rewriteLinkTarget(target, source)}${close}`,
  );
}

function stripLanguageSwitch(markdown) {
  return markdown.replace(
    /^(?:English \| \[[^\]]+\]\([^)]+\)|\[English\]\([^)]+\) \| 简体中文)\s*$/m,
    "",
  );
}

function titleOf(markdown, fallback) {
  return markdown.match(/^#\s+(.+)$/m)?.[1]?.trim() || fallback;
}

function navigation(lang) {
  const english = lang === "en";
  const base = english ? "/docs/en" : "/docs";
  return [
    ["quickstart", english ? "Quickstart" : "快速开始"],
    ["wave", english ? "Existing terminals" : "已有终端"],
    ["security", english ? "Security" : "安全说明"],
    ["self-hosting", english ? "Self-hosting" : "自托管"],
    ["faq", english ? "FAQ" : "常见问题"],
    ["security-policy", english ? "Security policy" : "安全策略"],
    ["protocol", english ? "Protocol" : "协议"],
  ]
    .map(
      ([slug, label]) =>
        `<a href="${base}/${slug}/"${slug === currentSlug ? ' aria-current="page"' : ""}>${label}</a>`,
    )
    .join("");
}

let currentSlug = "";

function pageTemplate({ document, title, body }) {
  const english = document.lang === "en";
  currentSlug = document.route.split("/").at(-1);
  const otherRoute = counterpartRoute(document);
  const otherLanguage = english ? "中文" : "English";
  const home = english ? "/" : "/zh/";
  const docsLanding = english ? "/docs/en/quickstart/" : "/docs/quickstart/";
  const description = escapeHtml(title);
  return `<!doctype html>
<html lang="${document.lang}">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <meta name="description" content="${description}" />
    <meta name="theme-color" content="#080b09" />
    <title>${escapeHtml(title)} · TTYBeam Docs</title>
    <link rel="icon" href="/favicon.svg" type="image/svg+xml" />
    <link rel="stylesheet" href="/docs.css" />
  </head>
  <body>
    <header class="docs-header">
      <a class="docs-brand" href="${home}">
        <img src="/brand/logo-mark.svg" alt="" width="26" height="26" />
        <span>TTYBeam</span>
      </a>
      <nav class="docs-header-nav" aria-label="Documentation">
        <a href="${docsLanding}">${english ? "Docs" : "文档"}</a>
        <a href="${home}#security">${english ? "Security" : "安全"}</a>
        <a href="${home}#install">${english ? "Install" : "安装"}</a>
        ${otherRoute ? `<a class="docs-language" href="/${otherRoute}/" lang="${english ? "zh-CN" : "en"}">${otherLanguage}</a>` : ""}
      </nav>
    </header>
    <div class="docs-layout">
      <aside class="docs-sidebar">
        <p>${english ? "Documentation" : "文档"}</p>
        ${navigation(document.lang)}
        <a class="docs-github" href="https://github.com/tigerroarm/ttybeam">${english ? "Source on GitHub" : "GitHub 源码"}</a>
      </aside>
      <main class="docs-main">
        <article class="docs-content">
${body}
        </article>
      </main>
    </div>
    <footer class="docs-footer">
      <a href="${home}">TTYBeam</a>
      <span>${english ? "Independent project. Not affiliated with Wave Terminal." : "独立项目，与 Wave Terminal 没有隶属关系。"}</span>
    </footer>
  </body>
</html>
`;
}

rmSync(outputRoot, { recursive: true, force: true });

for (const document of documents) {
  const sourcePath = join(repoRoot, document.source);
  const original = readFileSync(sourcePath, "utf8");
  const markdown = rewriteMarkdownLinks(
    stripLanguageSwitch(original),
    document.source,
  );
  const body = marked.parse(markdown, { gfm: true });
  const title = titleOf(original, document.label);
  const target = join(outputRoot, document.route.replace(/^docs\/?/, ""), "index.html");
  mkdirSync(dirname(target), { recursive: true });
  writeFileSync(target, pageTemplate({ document, title, body }));
}

console.log(`Generated ${documents.length} documentation pages in site/public/docs`);
