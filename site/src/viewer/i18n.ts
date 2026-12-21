export type ViewerLocale = "en" | "zh-CN";

const staticChinese: Record<string, string> = {
  "skip.terminal": "跳到终端",
  "brand.home": "返回 TTYBeam 首页",
  "product.viewer": "远程",
  "workspace.label": "工作区",
  "connection.connecting": "正在连接",
  "permission.read": "只读",
  "permission.write": "可操作",
  "copy.selection": "复制终端中的选中文字",
  "copy.selectionTitle": "复制选中文字",
  "docs.security": "查看安全说明",
  "docs.securityTitle": "安全说明",
  "warning.writeLead": "可操作模式：拿到完整链接的人能输入命令、创建终端。",
  "warning.writeText": "链接等同于这个工作区的访问权限。只发给你信任的人，不要公开发布。",
  "sessions.label": "终端会话",
  "sessions.new": "新终端",
  "terminal.label": "远程终端",
  "terminal.workspace": "终端工作区",
  "terminal.waiting": "等待终端信息",
  "terminal.sync": "每个终端独立运行，多个查看端实时同步",
  "terminal.input": "终端输出与输入区域",
  "overlay.title": "正在连接…",
  "overlay.kicker": "加密会话",
  "overlay.text": "正在建立加密 WebSocket，并等待发起分享的电脑确认工作区。",
  "overlay.retry": "立即重试",
  "overlay.hint": "密钥只保留在当前页面内存中，不会发送给页面服务器；刷新需重新打开原链接。",
  "footer.e2ee": "端到端加密",
  "footer.osc52": "OSC 52 剪贴板写入已拦截",
  "footer.waiting": "等待连接",
  "ime.title": "中文输入",
  "ime.description": "先在本机完成输入法组合，再发送到终端",
  "ime.close": "关闭中文输入面板",
  "ime.placeholder": "例如：请帮我检查一下这段报错",
  "ime.newline": "换行",
  "ime.send": "发送文本",
  "ime.sendEnter": "发送并回车",
  "keys.label": "终端快捷键",
  "keys.esc": "Esc 键",
  "keys.tab": "Tab 键",
  "keys.ctrlC": "Control C",
  "keys.ctrlD": "Control D",
  "keys.ctrlZ": "Control Z",
  "keys.ctrlL": "Control L",
  "keys.paste": "粘贴",
  "keys.pasteButton": "粘贴",
  "keys.left": "左方向键",
  "keys.up": "上方向键",
  "keys.down": "下方向键",
  "keys.right": "右方向键",
  "keys.pipe": "竖线",
  "keys.slash": "斜杠",
  "keys.minus": "减号",
  "keys.underscore": "下划线",
  "keys.tilde": "波浪号",
  "keys.colon": "冒号",
  "keys.question": "问号",
  "keys.ime": "打开中文输入面板",
  "keys.imeButton": "中",
  "caption.main": "终端还在原电脑跑，这里能直接操作。",
  "caption.secure": "密钥只留内存 · 刷新需原链接",
};

export function detectViewerLocale(
  search: string,
  languages: readonly string[],
): ViewerLocale {
  const requested = new URLSearchParams(search).get("lang")?.trim().toLowerCase() ?? "";
  if (requested === "zh" || requested.startsWith("zh-")) {
    return "zh-CN";
  }
  if (requested === "en" || requested.startsWith("en-")) {
    return "en";
  }
  return languages.some((language) => /^zh(?:-|$)/i.test(language)) ? "zh-CN" : "en";
}

export function viewerText(locale: ViewerLocale, english: string, chinese: string): string {
  return locale === "zh-CN" ? chinese : english;
}

export function staticChineseViewerText(key: string): string | undefined {
  return staticChinese[key];
}

export function applyStaticViewerLocale(locale: ViewerLocale): void {
  document.documentElement.lang = locale;
  if (locale === "en") {
    return;
  }

  document.querySelectorAll<HTMLElement>("[data-i18n]").forEach((element) => {
    const key = element.getAttribute("data-i18n") ?? "";
    const value = key ? staticChineseViewerText(key) : undefined;
    if (value) {
      element.textContent = value;
    }
  });

  for (const [attribute, dataAttribute] of [
    ["aria-label", "i18nAriaLabel"],
    ["title", "i18nTitle"],
    ["placeholder", "i18nPlaceholder"],
  ] as const) {
    const selector = `[data-${dataAttribute.replace(/[A-Z]/g, (letter) => `-${letter.toLowerCase()}`)}]`;
    document.querySelectorAll<HTMLElement>(selector).forEach((element) => {
      const key = element.dataset[dataAttribute];
      const value = key ? staticChineseViewerText(key) : undefined;
      if (value) {
        element.setAttribute(attribute, value);
      }
    });
  }

  document.querySelectorAll<HTMLAnchorElement>("[data-href-zh]").forEach((element) => {
    const href = element.dataset.hrefZh;
    if (href) {
      element.href = href;
    }
  });
}
