const header = document.querySelector<HTMLElement>("#siteHeader");
const navToggle = document.querySelector<HTMLButtonElement>("#navToggle");
const primaryNav = document.querySelector<HTMLElement>("#primaryNav");
const toast = document.querySelector<HTMLElement>("#toast");
const demoShell = document.querySelector<HTMLElement>("#demoShell");
const demoPanel = document.querySelector<HTMLElement>("#demoPanel");
const demoFooter = document.querySelector<HTMLElement>(".demo-footnote");
let toastTimer: number | undefined;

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
  }, 2_600);
}

function closeNavigation(): void {
  header?.classList.remove("nav-open");
  navToggle?.setAttribute("aria-expanded", "false");
  navToggle?.setAttribute("aria-label", "打开导航");
}

navToggle?.addEventListener("click", () => {
  const open = header?.classList.toggle("nav-open") ?? false;
  navToggle.setAttribute("aria-expanded", String(open));
  navToggle.setAttribute("aria-label", open ? "关闭导航" : "打开导航");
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
  if (window.innerWidth > 930) {
    closeNavigation();
  }
});

function updateHeader(): void {
  header?.classList.toggle("is-scrolled", window.scrollY > 18);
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
  button.addEventListener("click", async () => {
    const selector = button.dataset.copy;
    const target = selector ? document.querySelector<HTMLElement>(selector) : null;
    const command = target?.textContent?.trim();
    if (!command) {
      showToast("没有找到要复制的命令", true);
      return;
    }

    try {
      await copyText(command);
      button.classList.add("is-copied");
      button.setAttribute("aria-label", "已复制");
      showToast("命令已复制");
      window.setTimeout(() => {
        button.classList.remove("is-copied");
        button.setAttribute("aria-label", "复制命令");
      }, 1_800);
    } catch {
      showToast("浏览器没有授予剪贴板权限", true);
    }
  });
});

const demoTabs = Array.from(document.querySelectorAll<HTMLButtonElement>("[data-demo-mode]"));

function setDemoMode(mode: string): void {
  if (!demoShell) {
    return;
  }
  demoShell.dataset.mode = mode;
  demoTabs.forEach((tab) => {
    const active = tab.dataset.demoMode === mode;
    tab.classList.toggle("is-active", active);
    tab.setAttribute("aria-selected", String(active));
    tab.tabIndex = active ? 0 : -1;
  });
  const activeTab = demoTabs.find((tab) => tab.dataset.demoMode === mode);
  if (demoPanel && activeTab) {
    demoPanel.setAttribute("aria-labelledby", activeTab.id);
  }
  if (demoFooter) {
    demoFooter.lastElementChild!.textContent =
      mode === "write"
        ? "协作模式：可输入链接等同于把当前 shell 权限交给对方。"
        : "屏幕不会被捕获或上传。";
  }
}

demoTabs.forEach((tab, index) => {
  tab.addEventListener("click", () => setDemoMode(tab.dataset.demoMode ?? "read"));
  tab.addEventListener("keydown", (event) => {
    if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) {
      return;
    }
    event.preventDefault();
    let nextIndex = index;
    if (event.key === "ArrowLeft") {
      nextIndex = (index - 1 + demoTabs.length) % demoTabs.length;
    } else if (event.key === "ArrowRight") {
      nextIndex = (index + 1) % demoTabs.length;
    } else if (event.key === "Home") {
      nextIndex = 0;
    } else if (event.key === "End") {
      nextIndex = demoTabs.length - 1;
    }
    const nextTab = demoTabs[nextIndex];
    nextTab?.focus();
    if (nextTab?.dataset.demoMode) {
      setDemoMode(nextTab.dataset.demoMode);
    }
  });
});

const currentYear = document.querySelector<HTMLElement>("#currentYear");
if (currentYear) {
  currentYear.textContent = String(new Date().getFullYear());
}

function animateHeroTerminal(): void {
  const terminal = document.querySelector<HTMLElement>("#heroTerminal");
  if (!terminal || window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
    return;
  }

  const lines = Array.from(terminal.querySelectorAll<HTMLElement>(".term-line"));
  lines.forEach((line, index) => {
    line.style.setProperty("--line-index", String(index));
  });
  terminal.classList.add("is-running");
}

animateHeroTerminal();
