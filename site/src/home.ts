const header = document.querySelector<HTMLElement>("#siteHeader");
const navToggle = document.querySelector<HTMLButtonElement>("#navToggle");
const primaryNav = document.querySelector<HTMLElement>("#primaryNav");
const toast = document.querySelector<HTMLElement>("#toast");
let toastTimer: number | undefined;
const isChinese = document.documentElement.lang.toLowerCase().startsWith("zh");
const labels = isChinese
  ? {
      openNavigation: "打开导航",
      closeNavigation: "关闭导航",
      nothingToCopy: "没有可复制的内容",
      copied: "已复制",
      copyFailed: "浏览器没有授予剪贴板权限",
      copiedLabel: "已复制",
    }
  : {
      openNavigation: "Open navigation",
      closeNavigation: "Close navigation",
      nothingToCopy: "Nothing to copy",
      copied: "Copied to clipboard",
      copyFailed: "Clipboard permission was denied",
      copiedLabel: "Copied",
    };

function showToast(message: string, error = false): void {
  if (!toast) {
    return;
  }
  if (toastTimer !== undefined) {
    window.clearTimeout(toastTimer);
  }
  toast.textContent = message;
  toast.classList.toggle("is-error", error);
  toast.classList.add("is-visible");
  toastTimer = window.setTimeout(() => {
    toast.classList.remove("is-visible");
  }, 2_400);
}

function closeNavigation(): void {
  header?.classList.remove("nav-open");
  navToggle?.setAttribute("aria-expanded", "false");
  navToggle?.setAttribute("aria-label", labels.openNavigation);
}

navToggle?.addEventListener("click", () => {
  const open = header?.classList.toggle("nav-open") ?? false;
  navToggle.setAttribute("aria-expanded", String(open));
  navToggle.setAttribute("aria-label", open ? labels.closeNavigation : labels.openNavigation);
});

primaryNav?.addEventListener("click", (event) => {
  if ((event.target as HTMLElement).closest("a")) {
    closeNavigation();
  }
});

document.addEventListener("keydown", (event) => {
  if (event.key === "Escape" && header?.classList.contains("nav-open")) {
    closeNavigation();
    navToggle?.focus();
  }
});

window.addEventListener("resize", () => {
  if (window.innerWidth > 680) {
    closeNavigation();
  }
});

function updateHeader(): void {
  header?.classList.toggle("is-scrolled", window.scrollY > 10);
}

updateHeader();
window.addEventListener("scroll", updateHeader, { passive: true });

async function copyText(text: string): Promise<void> {
  if (navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(text);
    return;
  }

  const textarea = document.createElement("textarea");
  textarea.value = text;
  textarea.setAttribute("readonly", "");
  textarea.style.position = "fixed";
  textarea.style.opacity = "0";
  document.body.append(textarea);
  textarea.select();
  const copied = document.execCommand("copy");
  textarea.remove();
  if (!copied) {
    throw new Error("copy_failed");
  }
}

document.querySelectorAll<HTMLButtonElement>("[data-copy]").forEach((button) => {
  const defaultLabel = button.getAttribute("aria-label") ?? labels.copiedLabel;
  button.addEventListener("click", async () => {
    const selector = button.dataset.copy;
    const target = selector ? document.querySelector<HTMLElement>(selector) : null;
    const command = target?.textContent?.trim();
    if (!command) {
      showToast(labels.nothingToCopy, true);
      return;
    }

    try {
      await copyText(command);
      button.classList.add("is-copied");
      button.setAttribute("aria-label", labels.copiedLabel);
      showToast(labels.copied);
      window.setTimeout(() => {
        button.classList.remove("is-copied");
        button.setAttribute("aria-label", defaultLabel);
      }, 1_600);
    } catch {
      showToast(labels.copyFailed, true);
    }
  });
});

const currentYear = document.querySelector<HTMLElement>("#currentYear");
if (currentYear) {
  currentYear.textContent = String(new Date().getFullYear());
}
