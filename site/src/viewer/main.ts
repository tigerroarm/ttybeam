import { FitAddon } from "@xterm/addon-fit";
import { Terminal } from "@xterm/xterm";
import "@xterm/xterm/css/xterm.css";
import {
  SnapshotAssembler,
  buildCloseSessionPayload,
  buildCreateSessionPayload,
  buildInputFramePayload,
  buildViewerHello,
  decodeBase64,
  deriveSessionKeys,
  isViewerId,
  isWaveEmbeddedViewer,
  isWorkspaceSessionId,
  candidateRelayUrls,
  openHostFrame,
  openOutputSequenceAccepted,
  parseViewerSession,
  sealInputFrame,
  sha256TextHex,
  splitUtf8Input,
  viewerURLWithoutFragment,
  type HostFrame,
  type SnapshotAcceptResult,
  type ViewerSession,
  type WorkspaceSessionSummary,
} from "./protocol";
import { reconnectDelayMs, RELAY_HANDSHAKE_TIMEOUT_MS, WORKSPACE_HANDSHAKE_TIMEOUT_MS } from "./connection-policy";
import { parsePastedShareLink } from "./share-link";
import { resizeTerminalAfterOutput, TerminalOutput } from "./terminal-output";
import { applyStaticViewerLocale, detectViewerLocale, viewerText } from "./i18n";

type ConnectionKind = "connecting" | "online" | "offline" | "error" | "ended";

interface ViewerState {
  ready: boolean;
  ended: boolean;
  hasWorkspace: boolean;
  hostAllowsInput: boolean;
  hostAway: boolean;
  paused: boolean;
}

interface SessionView {
  id: string;
  title: string;
  cols: number;
  rows: number;
  closable: boolean;
  kind: string;
  exited: boolean;
  mount: HTMLDivElement;
  terminal: Terminal;
  fitAddon: FitAddon;
  snapshotAssembler: SnapshotAssembler;
  output: TerminalOutput;
}

const quickKeyValues: Record<string, string> = {
  esc: "\u001b",
  tab: "\t",
  "ctrl-c": "\u0003",
  "ctrl-d": "\u0004",
  "ctrl-z": "\u001a",
  "ctrl-l": "\u000c",
  left: "\u001b[D",
  up: "\u001b[A",
  down: "\u001b[B",
  right: "\u001b[C",
};

const viewerLanguages =
  navigator.languages && navigator.languages.length > 0
    ? navigator.languages
    : [navigator.language];
const viewerLocale = detectViewerLocale(window.location.search, viewerLanguages);
const t = (english: string, chinese: string): string =>
  viewerText(viewerLocale, english, chinese);

applyStaticViewerLocale(viewerLocale);

const sessionErrorCopy = {
  missing_room: {
    title: t("Link is missing a room", "链接里没有房间标识"),
    text: t(
      "Copy the full link from the source computer. The path should contain /t/<room>.",
      "请重新复制源电脑给出的完整链接，路径里应当有 /t/<room>。",
    ),
  },
  missing_key: {
    title: t("Reopen the workspace", "重新打开工作区"),
    text: t(
      "Paste the original share link below. For your privacy, TTYBeam removes the key from the address bar after opening the session. Refreshing the page does not mean the original link expired.",
      "在下方粘贴原分享链接即可继续。为保护会话，TTYBeam 打开终端后会从地址栏移除密钥。刷新页面不代表原链接已过期。",
    ),
  },
  invalid_room: {
    title: t("Room ID is not valid", "房间标识无效"),
    text: t(
      "The room part of this link is malformed. Generate a new share on the source computer.",
      "链接里的房间部分格式不对。请回到源电脑，重新生成一条分享链接。",
    ),
  },
  invalid_key: {
    title: t("Key format is not valid", "终端密钥格式无效"),
    text: t(
      "The key was truncated or changed. Open the original link again and do not edit anything after #.",
      "密钥被截断或改动过。请重新打开源电脑输出的原链接，不要手工改 # 后面的内容。",
    ),
  },
} as const;

function byId<T extends HTMLElement>(id: string): T {
  const element = document.getElementById(id);
  if (!element) {
    throw new Error(`missing_element:${id}`);
  }
  return element as T;
}

const elements = {
  app: byId<HTMLDivElement>("viewerApp"),
  roomId: byId<HTMLElement>("roomId"),
  connectionBadge: byId<HTMLSpanElement>("connectionBadge"),
  connectionLabel: byId<HTMLElement>("connectionLabel"),
  permissionBadge: byId<HTMLSpanElement>("permissionBadge"),
  permissionBadgeWrite: byId<HTMLSpanElement>("permissionBadgeWrite"),
  writeWarning: byId<HTMLElement>("writeWarning"),
  terminalStack: byId<HTMLDivElement>("terminalStack"),
  terminalShell: byId<HTMLElement>("terminalShell"),
  sessionTabs: byId<HTMLDivElement>("sessionTabs"),
  newSession: byId<HTMLButtonElement>("newSession"),
  sessionTitle: byId<HTMLElement>("sessionTitle"),
  hostSize: byId<HTMLElement>("hostSize"),
  overlay: byId<HTMLElement>("connectionOverlay"),
  overlayKicker: byId<HTMLElement>("overlayKicker"),
  overlayTitle: byId<HTMLElement>("overlayTitle"),
  overlayText: byId<HTMLElement>("overlayText"),
  overlayHint: byId<HTMLElement>("overlayHint"),
  retryButton: byId<HTMLButtonElement>("retryButton"),
  pastePanel: byId<HTMLDivElement>("pasteSharePanel"),
  pasteInput: byId<HTMLInputElement>("pasteShareInput"),
  pasteLabel: byId<HTMLLabelElement>("pasteShareLabel"),
  pasteOpen: byId<HTMLButtonElement>("pasteShareOpen"),
  pasteError: byId<HTMLParagraphElement>("pasteShareError"),
  reconnectStatus: byId<HTMLElement>("reconnectStatus"),
  copySelection: byId<HTMLButtonElement>("copySelection"),
  mobileInputUi: byId<HTMLElement>("mobileInputUi"),
  quickKeys: byId<HTMLElement>("quickKeys"),
  imeComposer: byId<HTMLElement>("imeComposer"),
  imeInput: byId<HTMLTextAreaElement>("imeInput"),
  imeTrigger: byId<HTMLButtonElement>("imeTrigger"),
  imeClose: byId<HTMLButtonElement>("imeClose"),
  imeSend: byId<HTMLButtonElement>("imeSend"),
  imeSendEnter: byId<HTMLButtonElement>("imeSendEnter"),
  imeNewline: byId<HTMLButtonElement>("imeNewline"),
  imeCompositionHint: byId<HTMLElement>("imeCompositionHint"),
  toast: byId<HTMLElement>("viewerToast"),
  liveStatus: byId<HTMLElement>("liveStatus"),
  secureContextLabel: byId<HTMLElement>("secureContextLabel"),
};

const sessionViews = new Map<string, SessionView>();
let activeView: SessionView | null = null;

startViewer();

function startViewer(): void {
  const sessionResult = parseViewerSession(
    window.location.pathname,
    window.location.search,
    window.location.hash,
  );

  const embeddedInWave = isWaveEmbeddedViewer(window.location.search);

  if (window.location.hash && !embeddedInWave) {
    try {
      window.history.replaceState(
        null,
        "",
        viewerURLWithoutFragment(window.location.pathname, window.location.search),
      );
    } catch {
      // Some older WebViews reject history replacement; the fragment still never hits the server.
    }
  }

  if (!sessionResult.ok) {
    renderSessionError(sessionResult.error);
    offerPasteRecovery();
    return;
  }

  connectViewer(sessionResult.session);
}

function offerPasteRecovery(): void {
  elements.pastePanel.hidden = false;
  elements.pasteLabel.textContent = t("Paste the original share link", "粘贴原分享链接");
  elements.pasteOpen.textContent = t("Open workspace", "打开工作区");
  const recover = () => {
    const result = parsePastedShareLink(elements.pasteInput.value, window.location.origin);
    elements.pasteInput.value = "";
    if (!result.ok) {
      elements.pasteError.textContent = result.error === "different_viewer"
        ? t("This link uses a different viewer. Open it directly in your browser.", "这条链接使用另一个查看页，请在浏览器中直接打开原链接。")
        : t("Paste the complete link, including the part after #.", "请粘贴完整链接，包括 # 后面的内容。");
      elements.pasteInput.focus();
      return;
    }
    elements.pastePanel.hidden = true;
    elements.pasteError.textContent = "";
    try {
      window.history.replaceState(null, "", result.pathname + result.search);
    } catch {
      // The pasted key stays in memory even when a WebView rejects replaceState.
    }
    connectViewer(result.session);
  };
  elements.pasteOpen.addEventListener("click", recover);
  elements.pasteInput.addEventListener("keydown", (event) => {
    if (event.key === "Enter" && !event.isComposing) {
      event.preventDefault();
      recover();
    }
  });
}

function connectViewer(session: ViewerSession): void {
  void boot(session).catch((error: unknown) => {
    const message = error instanceof Error ? error.message : t("Unknown error", "未知错误");
    renderFatal(
      t("Viewer failed to start", "查看页启动失败"),
      t(
        "The browser could not initialize the encrypted terminal workspace.",
        "浏览器无法初始化加密终端工作区。",
      ),
      message === "missing_relay_url"
        ? t(
            "Set window.TTYBEAM_RELAY in config.js before deploying the viewer.",
            "部署查看页前，先在 config.js 里设置 window.TTYBEAM_RELAY。",
          )
        : t(
            "Open the original link again. If the problem continues, check that the browser supports WebCrypto and WebSocket.",
            "请重新打开源电脑给出的原链接。如果还是不行，检查浏览器是否支持 WebCrypto 和 WebSocket。",
          ),
    );
  });
}

function setConnection(kind: ConnectionKind, label: string): void {
  elements.connectionBadge.classList.remove(
    "is-connecting",
    "is-online",
    "is-offline",
    "is-error",
    "is-ended",
  );
  elements.connectionBadge.classList.add(`is-${kind}`);
  elements.connectionLabel.textContent = label;
  elements.liveStatus.textContent = label;
}

function showOverlay(
  kicker: string,
  title: string,
  text: string,
  hint: string,
  allowRetry: boolean,
): void {
  elements.overlay.classList.remove("has-error", "is-hidden");
  elements.overlayKicker.textContent = kicker;
  elements.overlayTitle.textContent = title;
  elements.overlayText.textContent = text;
  elements.overlayHint.textContent = hint;
  elements.retryButton.hidden = !allowRetry;
}

function hideOverlay(): void {
  elements.overlay.classList.add("is-hidden");
}

function applyPermissionUI(writable: boolean, known = true): void {
  elements.app.dataset.mode = writable ? "write" : "read";
  elements.permissionBadge.hidden = !known || writable;
  elements.permissionBadgeWrite.hidden = !known || !writable;
  elements.writeWarning.hidden = !writable;
  elements.mobileInputUi.hidden = !writable;
  elements.newSession.hidden = !writable;
}

function clearGlobalSessionViews(): void {
  for (const view of sessionViews.values()) {
    view.output.dispose();
    view.terminal.dispose();
    view.mount.remove();
  }
  sessionViews.clear();
  activeView = null;
  elements.sessionTabs.replaceChildren();
  elements.sessionTitle.textContent = t("Terminal workspace", "终端工作区");
  elements.hostSize.textContent = t("Waiting for terminal details", "等待终端信息");
}

function renderSessionError(error: keyof typeof sessionErrorCopy): void {
  clearGlobalSessionViews();
  applyPermissionUI(false, false);
  const needsOriginalLink = error === "missing_key";
  const status = needsOriginalLink
    ? t("Original link needed", "需要原分享链接")
    : t("Invalid link", "链接无效");
  elements.roomId.textContent = status;
  elements.sessionTitle.textContent = needsOriginalLink
    ? t("Reopen the workspace", "重新打开工作区")
    : t("Cannot open workspace", "无法打开工作区");
  elements.hostSize.textContent = "—";
  elements.reconnectStatus.textContent = t("Not connected", "未连接");
  elements.secureContextLabel.textContent = t(
    "The key never goes to the page server · reload needs the original link",
    "密钥不会发送给页面服务器 · 刷新需重新打开原链接",
  );
  setConnection("error", status);
  showOverlay(
    needsOriginalLink ? t("REOPEN WORKSPACE", "恢复工作区") : t("LINK ERROR", "链接错误"),
    sessionErrorCopy[error].title,
    sessionErrorCopy[error].text,
    needsOriginalLink
      ? t("If you no longer have it, ask the sender to resend it.", "如果找不到原链接，请让分享者再发一次。")
      : t("Get a fresh link from the source computer.", "请从源电脑重新获取链接。"),
    false,
  );
  elements.overlay.classList.add("has-error");
  document.title = `${status} · TTYBeam`;
}

function renderFatal(title: string, text: string, hint: string): void {
  clearGlobalSessionViews();
  applyPermissionUI(false);
  setConnection("error", t("Cannot connect", "无法连接"));
  showOverlay(t("VIEWER ERROR", "查看页错误"), title, text, hint, false);
  elements.overlay.classList.add("has-error");
  elements.reconnectStatus.textContent = t("Connection stopped", "已停止连接");
  elements.hostSize.textContent = "—";
  document.title = t("Connection error · TTYBeam", "连接错误 · TTYBeam");
}

async function boot(session: ViewerSession): Promise<void> {
  if (!globalThis.crypto?.subtle) {
    throw new Error("webcrypto_unavailable");
  }
  if (!window.isSecureContext) {
    showToast(
      t(
        "This page is not a secure context. The browser may disable WebCrypto.",
        "当前页面不是安全上下文，浏览器可能禁用 WebCrypto。",
      ),
      "error",
    );
  }

  const writable = session.mode === "write";
  applyPermissionUI(writable);
  elements.roomId.textContent = session.roomId;
  elements.roomId.title = session.roomId;
  document.title = writable
    ? t("Terminal workspace · TTYBeam", "终端工作区 · TTYBeam")
    : t("Read-only workspace · TTYBeam", "只读工作区 · TTYBeam");

  const configuredRelay = window.TTYBEAM_RELAY || import.meta.env.VITE_RELAY_URL || "";
  const relayUrls = candidateRelayUrls(configuredRelay, window.TTYBEAM_RELAY_FALLBACK || "", session.roomId);
  let relayIndex = 0;
  const [authHex, keys] = await Promise.all([
    sha256TextHex(session.outSecret),
    deriveSessionKeys(session.outSecret, session.inSecret, session.roomId),
  ]);

  let compactViewport = compactViewer();
  let activeFontSize = compactViewport ? 11.5 : 13.5;
  let imeSending = false;

  const state: ViewerState = {
    ready: false,
    ended: false,
    hasWorkspace: false,
    hostAllowsInput: false,
    hostAway: false,
    paused: false,
  };
  let socket: WebSocket | null = null;
  let handshakeTimer: number | undefined;
  let reconnectTimer: number | undefined;
  let toastTimer: number | undefined;
  let reconnectAttempt = 0;
  let roomMisses = 0;
  let focusCreatedSession = false;
  let previouslyUsable = false;
  let connectGeneration = 0;
  let viewerId: string | null = null;
  let nextInputSeq = 0n;
  let lastOutputSeq: bigint | null = null;
  let inputQueue: Promise<void> = Promise.resolve();
  let frameQueue: Promise<void> = Promise.resolve();
  let decryptFailureShown = false;
  let snapshotWarningAt = 0;
  let staleOutputWarningAt = 0;
  let fitFrame = 0;

  wireCopySelection();
  wireQuickKeys();
  wireImeComposer();
  updateInputAvailability();

  elements.newSession.addEventListener("click", () => {
    createRemoteSession();
  });

  elements.retryButton.addEventListener("click", () => {
    reconnectAttempt = 0;
    roomMisses = 0;
    relayIndex = 0;
    state.paused = false;
    connect();
  });

  const resumeConnection = () => {
    if (!socket && !state.ended && !state.paused) {
      clearReconnectTimer();
      reconnectAttempt = 0;
      connect();
    }
  };

  window.addEventListener("online", resumeConnection);
  window.addEventListener("pageshow", resumeConnection);
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") {
      resumeConnection();
    }
  });

  let resizeFrame = 0;
  const refitViewer = () => {
    window.cancelAnimationFrame(resizeFrame);
    resizeFrame = window.requestAnimationFrame(() => {
      syncCompactViewport();
      if (!state.hasWorkspace) {
        fitTerminalLocally();
      }
      scheduleTerminalFit();
    });
  };
  window.addEventListener("resize", refitViewer);
  window.visualViewport?.addEventListener("resize", refitViewer);
  window.visualViewport?.addEventListener("scroll", refitViewer);
  syncViewerHeight();

  function syncViewerHeight(): void {
    const viewport = window.visualViewport;
    const height = viewport?.height ?? window.innerHeight;
    const offset = viewport?.offsetTop ?? 0;
    if (height > 0) {
      document.documentElement.style.setProperty("--viewer-height", `${Math.round(height)}px`);
    }
    document.documentElement.style.setProperty("--viewer-offset", `${Math.round(offset)}px`);
  }

  function syncCompactViewport(): void {
    syncViewerHeight();
    const next = compactViewer();
    if (next === compactViewport) {
      return;
    }
    compactViewport = next;
    activeFontSize = next ? 11.5 : 13.5;
    if (activeView) {
      activeView.terminal.options.fontSize = activeFontSize;
    }
  }

  scheduleTerminalFit();
  connect();

  function createSessionView(summary: WorkspaceSessionSummary): SessionView | null {
    const id = summary.id;
    if (!isWorkspaceSessionId(id)) {
      return null;
    }
    const existing = sessionViews.get(id);
    if (existing) {
      return existing;
    }

    const mount = document.createElement("div");
    mount.className = "terminal-mount";
    mount.dataset.sessionId = id;
    mount.hidden = true;
    mount.setAttribute(
      "aria-label",
      t(`Terminal ${summary.title || id}`, `终端 ${summary.title || id}`),
    );
    elements.terminalStack.appendChild(mount);

    const terminal = new Terminal({
      allowTransparency: true,
      convertEol: false,
      cursorBlink: true,
      cursorStyle: "bar",
      disableStdin: !writable,
      fontFamily:
        'ui-monospace, "SFMono-Regular", "Cascadia Code", "Roboto Mono", Menlo, Consolas, "Liberation Mono", monospace',
      fontSize: activeFontSize,
      fontWeight: "400",
      fontWeightBold: "600",
      letterSpacing: 0,
      lineHeight: 1.28,
      minimumContrastRatio: 4.5,
      rightClickSelectsWord: true,
      scrollback: 5_000,
      smoothScrollDuration: 90,
      theme: {
        background: "#0d0f0d",
        foreground: "#d8dbd2",
        cursor: "#9be7b5",
        cursorAccent: "#07100b",
        selectionBackground: "#24523a",
        selectionForeground: "#f4fff7",
        black: "#07100b",
        red: "#ff8585",
        green: "#9be7b5",
        yellow: "#e5b36b",
        blue: "#a6c7d3",
        magenta: "#d9a7ff",
        cyan: "#7cf4ff",
        white: "#d4e3da",
        brightBlack: "#5f7568",
        brightRed: "#ff9d9d",
        brightGreen: "#a9ffd0",
        brightYellow: "#ffd09b",
        brightBlue: "#9ce9ff",
        brightMagenta: "#e7c8ff",
        brightCyan: "#aff8ff",
        brightWhite: "#f5fff8",
      },
    });
    const fitAddon = new FitAddon();
    terminal.loadAddon(fitAddon);
    terminal.parser.registerOscHandler(52, () => {
      showToast(
        t(
          "Blocked an OSC 52 clipboard write. Select and copy text yourself in a terminal you trust.",
          "已拦截 OSC 52 剪贴板写入。请只在信任的终端里手动选择并复制。",
        ),
        "error",
        5_500,
      );
      return true;
    });
    terminal.onData((data) => {
      const current = sessionViews.get(id);
      if (!current || current.exited) {
        return;
      }
      queueInput(id, data);
    });
    terminal.onSelectionChange(() => {
      if (activeView?.id === id) {
        updateCopyAvailability();
      }
    });
    terminal.open(mount);

    const view: SessionView = {
      id,
      title:
        typeof summary.title === "string" && summary.title.trim()
          ? summary.title.trim()
          : t("Terminal", "终端"),
      cols: Number.isInteger(summary.cols) && summary.cols > 0 ? summary.cols : 100,
      rows: Number.isInteger(summary.rows) && summary.rows > 0 ? summary.rows : 32,
      closable: summary.closable === true,
      kind: summary.kind === "wave" ? "wave" : "pty",
      exited: false,
      mount,
      terminal,
      fitAddon,
      snapshotAssembler: new SnapshotAssembler(),
      output: new TerminalOutput((bytes, done) => terminal.write(bytes, done)),
    };
    sessionViews.set(id, view);
    if (writable && state.hostAllowsInput) {
      elements.mobileInputUi.hidden = false;
    }
    terminal.resize(view.cols, view.rows);
    renderSessionTabs();
    if (!activeView) {
      activateSession(id);
    }
    return view;
  }

  function activateSession(id: string): void {
    const view = sessionViews.get(id);
    if (!view) {
      return;
    }
    activeView = view;
    for (const candidate of sessionViews.values()) {
      candidate.mount.hidden = candidate.id !== id;
    }
    view.terminal.options.fontSize = activeFontSize;
    if (!window.matchMedia("(pointer: coarse)").matches) {
      view.terminal.focus();
    }
    elements.sessionTitle.textContent = view.title;
    elements.hostSize.textContent = `${view.cols} × ${view.rows}`;
    elements.terminalShell.dataset.input = canSendInput(id) ? "enabled" : "disabled";
    renderSessionTabs();
    updateInputAvailability();
    scheduleTerminalFit();
    updateCopyAvailability();
  }

  function renderSessionTabs(): void {
    elements.sessionTabs.replaceChildren();
    let index = 1;
    for (const view of sessionViews.values()) {
      const tabWrap = document.createElement("div");
      const showClose = view.closable && writable && state.hostAllowsInput;
      tabWrap.className = showClose ? "session-tab-wrap has-close" : "session-tab-wrap";

      const tab = document.createElement("button");
      tab.type = "button";
      tab.className = "session-tab";
      tab.setAttribute("role", "tab");
      tab.setAttribute("aria-selected", String(activeView?.id === view.id));
      tab.title = view.title;

      const number = document.createElement("span");
      number.className = "session-tab-index";
      number.textContent = String(index);
      const title = document.createElement("span");
      title.className = "session-tab-title";
      title.textContent = view.exited
        ? t(`${view.title} (exited)`, `${view.title}（已退出）`)
        : view.title;
      tab.append(number, title);
      if (view.kind === "wave") {
        const kind = document.createElement("span");
        kind.className = "session-tab-kind";
        kind.textContent = "WAVE";
        kind.title = t("This terminal belongs to the Wave workspace", "这个终端来自 Wave 工作区");
        tab.appendChild(kind);
      }
      tab.addEventListener("click", () => {
        activateSession(view.id);
      });
      tabWrap.appendChild(tab);

      if (showClose) {
        const close = document.createElement("button");
        close.type = "button";
        close.className = "session-tab-close";
        close.setAttribute(
          "aria-label",
          t(`Close ${view.title}`, `关闭 ${view.title}`),
        );
        close.title = t(`Close ${view.title}`, `关闭 ${view.title}`);
        close.innerHTML = '<svg class="icon" aria-hidden="true"><use href="#icon-close"></use></svg>';
        close.disabled = !canUseRemoteInput();
        close.addEventListener("click", (event) => {
          event.stopPropagation();
          closeRemoteSession(view.id);
        });
        tabWrap.appendChild(close);
      }
      elements.sessionTabs.appendChild(tabWrap);
      index += 1;
    }
    elements.newSession.disabled = !canUseRemoteInput();
  }

  function clearSessionViews(): void {
    clearGlobalSessionViews();
  }

  function removeSessionView(id: string): void {
    const view = sessionViews.get(id);
    if (!view) {
      return;
    }
    const wasActive = activeView?.id === id;
    view.output.dispose();
    view.terminal.dispose();
    view.mount.remove();
    sessionViews.delete(id);
    if (wasActive) {
      activeView = null;
      const next = sessionViews.values().next().value as SessionView | undefined;
      if (next) {
        activateSession(next.id);
      }
    }
    renderSessionTabs();
    if (sessionViews.size === 0) {
      showWorkspaceEmpty();
    }
  }

  function showWorkspaceEmpty(): void {
    elements.mobileInputUi.hidden = true;
    setConnection("online", t("Workspace is empty", "工作区为空"));
    showOverlay(
      t("WORKSPACE EMPTY", "工作区为空"),
      t("No terminals yet", "还没有终端"),
      writable && state.hostAllowsInput
        ? t(
            "Choose New terminal above to start another shell on the source computer.",
            "点上面的“新终端”，在源电脑上再开一个 shell。",
          )
        : t(
            "This workspace has no terminals. A read-only link cannot create one.",
            "这个工作区现在没有终端。只读链接不能新建终端。",
          ),
      t(
        "The workspace is still connected. A new terminal will appear here as soon as it starts.",
        "工作区还连着；终端建好后会马上出现在这里。",
      ),
      false,
    );
  }

  function fitTerminalLocally(): void {
    if (!activeView) {
      return;
    }
    if (activeView.mount.clientWidth <= 0 || activeView.mount.clientHeight <= 0) {
      return;
    }
    try {
      activeView.fitAddon.fit();
    } catch {
      // Host dimensions remain authoritative; this only affects the local viewport.
    }
  }

  function scheduleTerminalFit(): void {
    window.cancelAnimationFrame(fitFrame);
    fitFrame = window.requestAnimationFrame(applyTerminalFit);
  }

  function applyTerminalFit(): void {
    const view = activeView;
    if (!view || view.mount.clientWidth <= 0) {
      return;
    }
    const screen = view.mount.querySelector<HTMLElement>(".xterm-screen");
    if (!screen) {
      return;
    }

    if (!compactViewer()) {
      if (activeFontSize !== 13.5) {
        activeFontSize = 13.5;
        view.terminal.options.fontSize = activeFontSize;
      }
      return;
    }

    const availableWidth = Math.max(0, view.mount.clientWidth - 12);
    const screenWidth = screen.offsetWidth;
    if (availableWidth <= 0 || screenWidth <= 0) {
      return;
    }

    let nextFontSize = activeFontSize;
    if (screenWidth > availableWidth) {
      nextFontSize = Math.max(6, Math.floor(((activeFontSize * availableWidth) / screenWidth) * 10) / 10);
    } else if (activeFontSize < 11.5 && screenWidth < availableWidth * 0.95) {
      nextFontSize = Math.min(
        11.5,
        Math.floor(((activeFontSize * availableWidth * 0.98) / screenWidth) * 10) / 10,
      );
    }

    if (Math.abs(nextFontSize - activeFontSize) >= 0.1) {
      activeFontSize = nextFontSize;
      view.terminal.options.fontSize = activeFontSize;
    }
  }

  function canUseRemoteInput(): boolean {
    return (
      writable &&
      state.ready &&
      state.hasWorkspace &&
      !state.ended &&
      !state.paused &&
      state.hostAllowsInput &&
      !state.hostAway &&
      socket?.readyState === WebSocket.OPEN &&
      Boolean(keys.inputKey)
    );
  }

  function canSendInput(sid: string | undefined): boolean {
    if (!sid || !canUseRemoteInput()) {
      return false;
    }
    const view = sessionViews.get(sid);
    return Boolean(view && !view.exited);
  }

  function updateInputAvailability(): void {
    const available = canSendInput(activeView?.id);
    for (const button of elements.quickKeys.querySelectorAll<HTMLButtonElement>("button")) {
      button.disabled = !available;
    }
    elements.imeSend.disabled = !available || imeSending;
    elements.imeSendEnter.disabled = !available || imeSending;
    elements.imeNewline.disabled = !available;
    elements.terminalShell.dataset.input = available ? "enabled" : "disabled";
    const canWrite = canUseRemoteInput();
    elements.newSession.disabled = !canWrite;
    for (const button of elements.sessionTabs.querySelectorAll<HTMLButtonElement>(".session-tab-close")) {
      button.disabled = !canWrite;
    }
    if (activeView) activeView.terminal.options.disableStdin = !available;
  }

  function connect(): void {
    if (state.ended) {
      return;
    }

    clearReconnectTimer();
    clearHandshakeTimer();
    closeSocket();
    connectGeneration += 1;
    const generation = connectGeneration;
    viewerId = null;
    nextInputSeq = 0n;
    frameQueue = Promise.resolve();
    inputQueue = Promise.resolve();
    state.ready = false;
    state.hasWorkspace = false;
    state.hostAllowsInput = false;
    state.hostAway = false;
    decryptFailureShown = false;
    updateInputAvailability();
    setConnection("connecting", t("Connecting", "正在连接"));
    elements.reconnectStatus.textContent = t("Opening WebSocket", "正在建立 WebSocket");
    if (!previouslyUsable || sessionViews.size === 0) showOverlay(
      t("SECURE WORKSPACE", "加密工作区"),
      t("Connecting…", "正在连接…"),
      t(
        "Opening an encrypted WebSocket and waiting for the source computer to confirm the workspace.",
        "正在建立加密 WebSocket，并等待源电脑确认工作区。",
      ),
      t(
        "The key stays in this page's memory and never goes to the page server. Reloading needs the original link.",
        "密钥只留在当前页面内存里，不会发给页面服务器；刷新时要重新打开原链接。",
      ),
      false,
    );
    else hideOverlay();

    const ws = new WebSocket(relayUrls[relayIndex] ?? relayUrls[0]);
    socket = ws;
    ws.binaryType = "arraybuffer";

    startHandshakeTimer(ws, RELAY_HANDSHAKE_TIMEOUT_MS);

    ws.onopen = () => {
      if (generation !== connectGeneration || socket !== ws) {
        return;
      }
      ws.send(buildViewerHello(authHex, viewerName()));
    };

    ws.onmessage = (event: MessageEvent<unknown>) => {
      if (generation !== connectGeneration || socket !== ws) {
        return;
      }
      if (typeof event.data === "string") {
        handleControlMessage(event.data);
        return;
      }
      if (!state.ready || !(event.data instanceof ArrayBuffer)) {
        return;
      }
      const binary = new Uint8Array(event.data);
      frameQueue = frameQueue
        .then(() => {
          if (generation !== connectGeneration) {
            return;
          }
          return processHostFrame(binary, generation);
        })
        .catch(() => {
          showToast(t("Could not process a terminal frame; it was skipped.", "终端帧处理失败，已跳过。"), "error");
        });
    };

    ws.onclose = () => {
      if (generation !== connectGeneration || socket !== ws) {
        return;
      }
      clearHandshakeTimer();
      socket = null;
      state.ready = false;
      updateInputAvailability();
      if (state.ended) {
        return;
      }
      if (state.paused) {
        setConnection("error", t("Connection paused", "连接已暂停"));
        elements.reconnectStatus.textContent = t("Waiting for a manual retry", "等待手动重试");
        return;
      }
      if (!state.hasWorkspace && relayIndex + 1 < relayUrls.length) {
        relayIndex += 1;
        connect();
        return;
      }
      relayIndex = 0;
      scheduleReconnect();
    };

    ws.onerror = () => {
      // Close handles both network errors and reconnect scheduling.
    };
  }

  function handleControlMessage(raw: string): void {
    let message: Record<string, unknown>;
    try {
      const parsed: unknown = JSON.parse(raw);
      if (!parsed || typeof parsed !== "object") {
        return;
      }
      message = parsed as Record<string, unknown>;
    } catch {
      return;
    }

    if (message.t === "ready") {
      if (state.ready) {
        showToast(
          t("Received a duplicate relay-ready message; it was ignored.", "收到重复的 relay ready，已忽略。"),
          "error",
          5_000,
        );
        return;
      }
      if (message.v !== 1 || message.role !== "viewer" || message.room !== session.roomId) {
        state.paused = true;
        rejectConnection(
          t("Relay-ready mismatch", "relay ready 不匹配"),
          t(
            "Check that the relay version, room, and viewer protocol match.",
            "请检查 relay 版本、房间和查看页协议是否一致。",
          ),
        );
        return;
      }
      const assignedViewerId = typeof message.viewer_id === "string" ? message.viewer_id : "";
      if (!isViewerId(assignedViewerId)) {
        state.paused = true;
        rejectConnection(
          t("Relay did not assign a valid viewer ID", "relay 没有分配有效的 viewer ID"),
          t(
            "The relay and viewer protocol versions may not match. Update the relay and open the original link again.",
            "relay 和查看页的协议版本可能不一致。更新 relay 后重新打开原链接。",
          ),
        );
        return;
      }
      viewerId = assignedViewerId;
      nextInputSeq = 0n;
      state.ready = true;
      if (socket) startHandshakeTimer(socket, WORKSPACE_HANDSHAKE_TIMEOUT_MS);
      elements.reconnectStatus.textContent = t("Waiting for the host", "正在等待源电脑");
      updateInputAvailability();
      return;
    }

    if (message.t === "host") {
      if (message.event === "away") {
        state.hostAway = true;
        setConnection("connecting", t("Source computer reconnecting", "源电脑正在重连"));
        showToast(
          t(
            "The source computer lost the relay. Typing is paused until it returns.",
            "源电脑和中继断开了。它回来之前，输入会先停住。",
          ),
          "error",
          6_000,
        );
      } else if (message.event === "back") {
        state.hostAway = false;
        setConnection("online", t("Connected", "已连接"));
      }
      updateInputAvailability();
      return;
    }

    if (message.t === "peer") {
      const name = typeof message.name === "string" && message.name ? message.name : t("New browser", "新的浏览器");
      if (message.event === "join") {
        showToast(t(`${name} joined the workspace`, `${name} 已加入工作区`));
      } else if (message.event === "leave") {
        showToast(t(`${name} left the workspace`, `${name} 已离开工作区`));
      }
      return;
    }

    if (message.t === "error") {
      const code = typeof message.code === "string" ? message.code : "unknown";
      pauseForRelayError(code);
    }
  }

  async function processHostFrame(binary: Uint8Array, generation: number): Promise<void> {
    const assignedViewerId = viewerId;
    if (!assignedViewerId) {
      return;
    }

    let opened;
    try {
      opened = await openHostFrame(keys.outputKey, binary, session.roomId, assignedViewerId);
    } catch (error) {
      if (error instanceof Error && error.message === "unexpected_target") {
        const now = Date.now();
        if (now - staleOutputWarningAt >= 2_000) {
          staleOutputWarningAt = now;
          showToast(
            t("Ignored a directed frame meant for another viewer.", "收到发给别的查看端的定向帧，已忽略。"),
            "error",
            5_000,
          );
        }
        return;
      }
      if (!decryptFailureShown) {
        decryptFailureShown = true;
        showToast(
          t(
            "A terminal frame could not be decrypted. The link may be incomplete, or the source computer may be using a different protocol version.",
            "有终端帧解不开。链接可能不完整，或者源电脑用了不同的协议版本。",
          ),
          "error",
          6_000,
        );
      }
      return;
    }

    const payload = opened.payload;
    const anchorRequired =
      !state.hasWorkspace && (!opened.targeted || opened.payload.t !== "workspace");
    if (
      generation !== connectGeneration ||
      viewerId !== assignedViewerId ||
      anchorRequired ||
      !openOutputSequenceAccepted(lastOutputSeq, opened.seq)
    ) {
      if (generation === connectGeneration && viewerId === assignedViewerId) {
        const now = Date.now();
        if (now - staleOutputWarningAt >= 2_000) {
          staleOutputWarningAt = now;
          showToast(
            anchorRequired
              ? t(
                  "The first frame on this connection was not workspace data; it was dropped.",
                  "新连接的第一帧不是工作区信息，已丢弃。",
                )
              : t(
                  "Dropped an old output frame based on the global sequence.",
                  "收到旧输出帧，已按全局序号丢弃。",
                ),
            "error",
            5_000,
          );
        }
      }
      return;
    }
    lastOutputSeq = opened.seq;

    if (payload.t === "workspace") {
      loadWorkspace(payload);
      return;
    }
    state.hasWorkspace = true;

    if (payload.t === "session") {
      handleSessionEvent(payload);
      return;
    }

    if (payload.t === "meta") {
      await handleSessionMeta(payload, generation);
      return;
    }

    if (payload.t === "snapshot") {
      const sid = typeof payload.sid === "string" ? payload.sid : "";
      const view = sessionViews.get(sid);
      if (!view) {
        return;
      }
      const result = view.snapshotAssembler.accept(payload);
      if (result.kind === "ignored") {
        showSnapshotWarning(result);
        return;
      }
      if (result.seq === 0) {
        await view.output.flush();
        if (generation !== connectGeneration) return;
        view.terminal.reset();
      }
      const backpressure = view.output.enqueue(result.bytes);
      if (backpressure) await backpressure;
      if (result.kind === "complete") {
        await view.output.flush();
        if (generation === connectGeneration && activeView?.id === sid) {
          elements.reconnectStatus.textContent = t("Replay complete · live output", "回放完成 · 实时输出");
        }
      }
      return;
    }

    if (payload.t === "term") {
      const sid = typeof payload.sid === "string" ? payload.sid : "";
      const view = sessionViews.get(sid);
      if (!view || typeof payload.d !== "string") {
        return;
      }
      try {
        const bytes = decodeBase64(payload.d);
        const backpressure = view.output.enqueue(bytes);
        if (backpressure) await backpressure;
      } catch {
        showToast(t("Ignored malformed terminal output.", "收到格式错误的终端输出，已忽略。"), "error");
      }
      return;
    }

    if (payload.t === "exit") {
      const sid = typeof payload.sid === "string" ? payload.sid : "";
      const view = sessionViews.get(sid);
      if (view) {
        await view.output.flush();
        if (generation !== connectGeneration) return;
        view.exited = true;
        const code = typeof payload.code === "number" ? payload.code : null;
        showToast(
          code === null
            ? t(`${view.title} exited`, `${view.title} 已退出`)
            : t(`${view.title} exited (code ${code})`, `${view.title} 已退出（code ${code}）`),
        );
        renderSessionTabs();
        updateInputAvailability();
      }
    }
  }

  function loadWorkspace(payload: HostFrame): void {
    const writableHost = payload.writable === true;
    const sessions = Array.isArray(payload.sessions) ? payload.sessions : [];
    const previousActiveId = activeView?.id;
    clearSessionViews();
    state.hostAllowsInput = writableHost;
    state.hasWorkspace = true;
    state.ready = true;
    previouslyUsable = true;
    reconnectAttempt = 0;
    roomMisses = 0;
    clearHandshakeTimer();
    const canWrite = writable && writableHost;
    applyPermissionUI(canWrite);
    setConnection("online", canWrite
      ? t("Connected · writable", "已连接 · 可操作")
      : t("Connected · read-only", "已连接 · 只读"));

    for (const raw of sessions) {
      if (!raw || typeof raw !== "object") {
        continue;
      }
      const summary = raw as Partial<WorkspaceSessionSummary>;
      if (typeof summary.id !== "string" || !isWorkspaceSessionId(summary.id)) {
        continue;
      }
      createSessionView({
        id: summary.id,
        title: typeof summary.title === "string" ? summary.title : t("Terminal", "终端"),
        cols: typeof summary.cols === "number" ? summary.cols : 100,
        rows: typeof summary.rows === "number" ? summary.rows : 32,
        closable: summary.closable === true,
        kind: typeof summary.kind === "string" ? summary.kind : undefined,
      });
    }

    if (sessionViews.size > 0) {
      hideOverlay();
      elements.mobileInputUi.hidden = !(writable && writableHost);
      activeView = (previousActiveId ? sessionViews.get(previousActiveId) : undefined)
        ?? activeView ?? sessionViews.values().next().value ?? null;
      if (activeView) {
        activateSession(activeView.id);
      }
    } else {
      showWorkspaceEmpty();
    }

    updateInputAvailability();
    if (writable && !writableHost) {
      showToast(t("This workspace does not allow remote input.", "这个工作区没有开放远程输入。"), "error");
    }
    if (typeof payload.ttl === "number" && payload.ttl > 0) {
      elements.reconnectStatus.textContent = t(
        `About ${Math.ceil(payload.ttl / 60)} minutes left`,
        `工作区剩余约 ${Math.ceil(payload.ttl / 60)} 分钟`,
      );
    } else {
      elements.reconnectStatus.textContent = t("Live connection", "实时连接");
    }
  }

  function handleSessionEvent(payload: HostFrame): void {
    const event = typeof payload.event === "string" ? payload.event : "";
    if (event === "error") {
      const message =
        typeof payload.message === "string"
          ? payload.message
          : t("The terminal operation failed.", "终端操作失败。");
      showToast(message, "error", 5_000);
      return;
    }
    if (event === "ended") {
      const message =
        typeof payload.message === "string"
          ? payload.message
          : t("The workspace has ended.", "工作区已结束。");
      endWorkspace(message);
      return;
    }
    const raw = payload.session;
    if (!raw || typeof raw !== "object") {
      return;
    }
    const summary = raw as Partial<WorkspaceSessionSummary>;
    if (typeof summary.id !== "string" || !isWorkspaceSessionId(summary.id)) {
      return;
    }
    if (event === "add") {
      const view = createSessionView({
        id: summary.id,
        title: typeof summary.title === "string" ? summary.title : t("Terminal", "终端"),
        cols: typeof summary.cols === "number" ? summary.cols : 100,
        rows: typeof summary.rows === "number" ? summary.rows : 32,
        closable: summary.closable === true,
        kind: typeof summary.kind === "string" ? summary.kind : undefined,
      });
      if (view) {
        hideOverlay();
        if (!activeView || focusCreatedSession) {
          focusCreatedSession = false;
          activateSession(view.id);
        }
        showToast(t(`${view.title} created`, `${view.title} 已创建`));
      }
    } else if (event === "remove") {
      removeSessionView(summary.id);
    }
  }

  async function handleSessionMeta(payload: HostFrame, generation: number): Promise<void> {
    const sid = typeof payload.sid === "string" ? payload.sid : "";
    if (!isWorkspaceSessionId(sid)) {
      return;
    }
    let view = sessionViews.get(sid);
    if (!view) {
      const title =
        typeof payload.title === "string" ? payload.title : t("Terminal", "终端");
      view = createSessionView({
        id: sid,
        title,
        cols: typeof payload.cols === "number" ? payload.cols : 100,
        rows: typeof payload.rows === "number" ? payload.rows : 32,
      }) ?? undefined;
    }
    if (!view) {
      return;
    }
    const cols = Number(payload.cols);
    const rows = Number(payload.rows);
    if (Number.isInteger(cols) && Number.isInteger(rows) && cols >= 10 && rows >= 3) {
      const currentView = view;
      const isCurrent = () => generation === connectGeneration && sessionViews.get(sid) === currentView;
      await resizeTerminalAfterOutput(view.terminal, view.output, cols, rows, isCurrent);
      if (!isCurrent()) return;
      view.cols = cols;
      view.rows = rows;
    }
    // Only the authenticated workspace frame can grant input. Per-terminal
    // metadata may withdraw that permission, never widen it.
    if (payload.writable === false && state.hostAllowsInput) {
      state.hostAllowsInput = false;
      applyPermissionUI(false);
      setConnection("online", t("Connected · read-only", "已连接 · 只读"));
    }
    if (typeof payload.title === "string" && payload.title.trim()) {
      view.title = payload.title.trim().slice(0, 160);
    }
    view.exited = false;
    hideOverlay();
    renderSessionTabs();
    if (activeView?.id === view.id) {
      elements.sessionTitle.textContent = view.title;
      elements.hostSize.textContent = `${view.cols} × ${view.rows}`;
      document.title = `${view.title} · TTYBeam`;
      scheduleTerminalFit();
    }
    if (typeof payload.ttl === "number" && payload.ttl > 0) {
      elements.reconnectStatus.textContent = t(
        `About ${Math.ceil(payload.ttl / 60)} minutes left`,
        `工作区剩余约 ${Math.ceil(payload.ttl / 60)} 分钟`,
      );
    }
    updateInputAvailability();
  }

  function showSnapshotWarning(result: SnapshotAcceptResult): void {
    if (result.kind !== "ignored") {
      return;
    }
    const now = Date.now();
    if (now - snapshotWarningAt < 1_200) {
      return;
    }
    snapshotWarningAt = now;
    const copy = {
      duplicate: t(
        `Replay chunk #${result.seq} was already received; it was ignored.`,
        `回放分片 #${result.seq} 重复，已忽略。`,
      ),
      out_of_order: t(
        `Replay chunk arrived out of order (got #${result.seq}, waiting for #${result.expectedSeq}); it was ignored.`,
        `回放分片乱序（收到 #${result.seq}，等待 #${result.expectedSeq}），已忽略。`,
      ),
      too_many_chunks: t(
        "Replay exceeded 128 chunks; assembly stopped.",
        "回放超过 128 片，已停止拼接。",
      ),
      invalid: t("Replay chunk format is invalid; it was ignored.", "回放分片格式无效，已忽略。"),
    } as const;
    showToast(copy[result.reason], "error", 5_500);
    elements.reconnectStatus.textContent = t("Replay problem · retry available", "回放分片异常 · 可重试");
  }

  type InputSendResult = "sent" | "not-sent" | "partial";

  function queueInput(sid: string, text: string): Promise<InputSendResult> {
    if (!text) {
      return Promise.resolve("not-sent");
    }
    if (!canSendInput(sid)) {
      showToast(
        state.ready
          ? t("This terminal does not accept input.", "当前终端没有输入权限。")
          : t("Not connected yet; input was not sent.", "还没连上，输入没有发送。"),
        "error",
      );
      return Promise.resolve("not-sent");
    }
    const chunks = splitUtf8Input(text);
    return queueEncryptedPayloads(
      chunks.map((chunk) => buildInputFramePayload(sid, chunk)),
    );
  }

  function clampCreateDimension(
    value: number | undefined,
    minimum: number,
    maximum: number,
    fallback: number,
  ): number {
    if (typeof value !== "number" || !Number.isFinite(value)) {
      return fallback;
    }
    const rounded = Math.floor(value);
    if (rounded < minimum || rounded > maximum) {
      return fallback;
    }
    return rounded;
  }

  function proposeReadableCreateSize(): { cols: number; rows: number } | undefined {
    if (!activeView) {
      return undefined;
    }
    const terminal = activeView.terminal;
    const previous = terminal.options.fontSize;
    const readable = compactViewer() ? 11.5 : 13.5;
    if (previous !== readable) {
      terminal.options.fontSize = readable;
    }
    const proposed = activeView.fitAddon.proposeDimensions();
    if (previous !== readable) {
      terminal.options.fontSize = previous;
      scheduleTerminalFit();
    }
    return proposed;
  }

  function createRemoteSession(): void {
    if (!canUseRemoteInput()) {
      showToast(t("You cannot create a terminal right now.", "当前没有创建终端的权限。"), "error");
      return;
    }
    const proposed = proposeReadableCreateSize();
    const cols = clampCreateDimension(proposed?.cols ?? activeView?.terminal.cols, 20, 320, 100);
    const rows = clampCreateDimension(proposed?.rows ?? activeView?.terminal.rows, 5, 160, 32);
    focusCreatedSession = true;
    void queueEncryptedPayloads([buildCreateSessionPayload(cols, rows)]).then((result) => {
      if (result !== "sent") {
        focusCreatedSession = false;
      }
    });
  }

  function closeRemoteSession(sid: string): void {
    if (!canUseRemoteInput()) {
      showToast(t("You cannot close this terminal.", "当前没有关闭终端的权限。"), "error");
      return;
    }
    queueEncryptedPayloads([buildCloseSessionPayload(sid)]);
  }

  function queueEncryptedPayloads(payloads: unknown[]): Promise<InputSendResult> {
    if (!canUseRemoteInput() || !keys.inputKey) {
      showToast(
        state.ready
          ? t("This workspace does not allow input.", "当前工作区没有输入权限。")
          : t("Not connected yet; the action was not sent.", "还没连上，操作没有发送。"),
        "error",
      );
      return Promise.resolve("not-sent");
    }

    const generation = connectGeneration;
    const connectionViewerId = viewerId;
    const connectionSocket = socket;

    let sent = 0;
    const interrupted = (): InputSendResult => sent ? "partial" : "not-sent";
    const result = inputQueue
      .then(async (): Promise<InputSendResult> => {
        if (!canUseRemoteInput() || !keys.inputKey) {
          return interrupted();
        }
        for (const payload of payloads) {
          if (
            generation !== connectGeneration ||
            viewerId !== connectionViewerId ||
            socket !== connectionSocket ||
            !connectionSocket ||
            connectionSocket.readyState !== WebSocket.OPEN ||
            !keys.inputKey
          ) {
            return interrupted();
          }
          const seq = nextInputSeq;
          const frame = await sealInputFrame(
            keys.inputKey,
            payload,
            session.roomId,
            connectionViewerId ?? "",
            seq,
          );
          if (
            generation !== connectGeneration ||
            viewerId !== connectionViewerId ||
            socket !== connectionSocket ||
            connectionSocket.readyState !== WebSocket.OPEN
          ) {
            return interrupted();
          }
          connectionSocket.send(frame);
          nextInputSeq = seq + 1n;
          sent += 1;
        }
        return "sent";
      })
      .catch(() => {
        showToast(
          t(
            "Could not finish sending terminal input.",
            "终端输入没有完整发送。",
          ),
          "error",
        );
        return interrupted();
      });
    inputQueue = result.then(() => undefined);
    return result;
  }

  function sendQuickText(text: string): void {
    if (!activeView) {
      return;
    }
    queueInput(activeView.id, text);
  }

  async function pasteIntoTerminal(): Promise<void> {
    const destination = activeView;
    if (!writable || !destination) {
      return;
    }
    try {
      const text = await navigator.clipboard.readText();
      if (!text) {
        return;
      }
      if (activeView !== destination || sessionViews.get(destination.id) !== destination) {
        showToast(
          t(
            "The active terminal changed before the paste finished. Nothing was sent.",
            "粘贴完成前当前终端已经切换，内容没有发送。",
          ),
          "error",
        );
        return;
      }
      destination.terminal.paste(text);
    } catch {
      showToast(
        t(
          "The browser did not allow clipboard access. Paste into the IME box instead.",
          "浏览器没有给剪贴板权限。请改在输入面板里粘贴。",
        ),
        "error",
      );
    }
  }

  function wireQuickKeys(): void {
    for (const button of elements.quickKeys.querySelectorAll<HTMLButtonElement>("button")) {
      if (button === elements.imeTrigger) {
        continue;
      }
      button.addEventListener("click", (event) => {
        event.preventDefault();
        const key = button.dataset.quickKey;
        const character = button.dataset.quickChar;
        if (key === "paste") {
          void pasteIntoTerminal();
        } else if (key && quickKeyValues[key]) {
          sendQuickText(quickKeyValues[key]);
        } else if (character) {
          sendQuickText(character);
        }
      });
    }
  }

  let composingIme = false;

  function openImeComposer(): void {
    if (!writable) {
      return;
    }
    elements.imeComposer.hidden = false;
    elements.imeInput.focus();
    elements.imeCompositionHint.textContent = "";
  }

  function closeImeComposer(): void {
    elements.imeComposer.hidden = true;
    if (!window.matchMedia("(pointer: coarse)").matches) {
      activeView?.terminal.focus();
    }
  }

  function wireImeComposer(): void {
    elements.imeTrigger.addEventListener("click", openImeComposer);
    elements.imeClose.addEventListener("click", closeImeComposer);

    elements.imeInput.addEventListener("compositionstart", () => {
      composingIme = true;
      elements.imeCompositionHint.textContent = t("Composing…", "输入法组合中…");
    });
    elements.imeInput.addEventListener("compositionend", () => {
      composingIme = false;
      elements.imeCompositionHint.textContent = "";
    });
    elements.imeInput.addEventListener("keydown", (event) => {
      if (event.key !== "Enter" || event.shiftKey || event.isComposing || composingIme) {
        return;
      }
      event.preventDefault();
      sendImeText(true);
    });

    elements.imeSend.addEventListener("click", () => sendImeText(false));
    elements.imeSendEnter.addEventListener("click", () => sendImeText(true));
    elements.imeNewline.addEventListener("click", () => {
      elements.imeInput.value += "\n";
      elements.imeInput.focus();
    });
  }

  async function sendImeText(withEnter: boolean): Promise<void> {
    const text = elements.imeInput.value;
    if (!text || !activeView || imeSending) {
      return;
    }
    if (!canSendInput(activeView.id)) {
      showToast(
        t(
          "This terminal has no input channel right now; the text was not sent.",
          "当前终端没有可用的输入通道，文本没有发出去。",
        ),
        "error",
      );
      return;
    }
    const sid = activeView.id;
    imeSending = true;
    updateInputAvailability();
    elements.imeInput.focus();
    try {
      const result = await queueInput(sid, text + (withEnter ? "\r" : ""));
      if (result === "sent") {
        if (elements.imeInput.value === text) elements.imeInput.value = "";
      } else {
        showToast(result === "partial"
          ? t("Only part of the text was sent. Check the terminal before sending again.", "只发送了部分文本。请先检查终端，再决定是否重发。")
          : t("Text was not sent. Your draft is still here.", "文本没有发出，草稿已保留。"), "error", 5_500);
      }
    } finally {
      imeSending = false;
      updateInputAvailability();
    }
  }

  function updateCopyAvailability(): void {
    const hasSelection = Boolean(activeView?.terminal.hasSelection());
    elements.copySelection.toggleAttribute("data-ready", hasSelection);
    elements.copySelection.setAttribute("aria-disabled", String(!hasSelection));
  }

  function wireCopySelection(): void {
    elements.copySelection.setAttribute("aria-disabled", "true");
    elements.copySelection.addEventListener("click", async () => {
      const selection = activeView?.terminal.getSelection() ?? "";
      if (!selection) {
        showToast(t("Select some terminal text first, then copy.", "先在终端里选中文字，再点复制。"));
        return;
      }
      try {
        await navigator.clipboard.writeText(selection);
        showToast(
          t(`Copied ${selection.length} characters`, `已复制 ${selection.length} 个字符`),
        );
      } catch {
        showToast(
          t(
            "The browser denied clipboard access. Use the system selection menu to copy.",
            "浏览器没有给剪贴板权限。请用系统选择菜单复制。",
          ),
          "error",
        );
      }
    });
  }

  function scheduleReconnect(): void {
    relayIndex = 0;
    const delay = reconnectDelayMs(reconnectAttempt, previouslyUsable, Math.random());
    reconnectAttempt += 1;
    setConnection("offline", t("Connection lost", "连接已断开"));
    updateInputAvailability();
    elements.overlay.classList.remove("has-error");
    if (!previouslyUsable) showOverlay(
      t("CONNECTION LOST", "连接已断开"),
      t("Connection lost", "连接已断开"),
      t(
        "The source computer may have ended the workspace, or the network may be down. Keep this page open; it will reconnect.",
        "源电脑可能结束了工作区，也可能是网络断了。页面先别关，会自动重连。",
      ),
      t(
        "If the source computer exited, this link will not come back. If the network recovers, the page will receive the terminals again.",
        "如果源电脑已经退出，这条链接不会恢复。如果只是网络波动，重连后会重新收到全部终端。",
      ),
      true,
    );
    elements.reconnectStatus.textContent = delay < 1_000
      ? t("Reconnecting…", "正在重连…")
      : t(`Reconnecting in ${Math.ceil(delay / 1_000)}s`, `${Math.ceil(delay / 1_000)} 秒后重连`);
    clearReconnectTimer();
    reconnectTimer = window.setTimeout(connect, delay);
  }

  function pauseForRelayError(code: string): void {
    if (code === "room_not_found" && roomMisses < 2) {
      roomMisses += 1;
      scheduleReconnect();
      return;
    }
    if (code === "room_closed" || code === "room_expired") {
      endWorkspace(code === "room_expired"
        ? t("This share has expired.", "这次分享已经过期。")
        : t("The host ended this workspace.", "源电脑已经结束这次工作区。"));
      return;
    }
    state.ready = false;
    state.paused = true;
    updateInputAvailability();
    const messages: Record<string, string> = {
      room_full: t(
        "This workspace is full (the protocol limit is 8 viewers).",
        "这个工作区的连接数满了（协议上限 8 个）。",
      ),
      room_not_found: t(
        "The host may have stopped sharing, or this link may have expired.",
        "源电脑可能已停止分享，或者链接过期了。",
      ),
      room_closed: t(
        "The host ended this workspace.",
        "源电脑已经结束这次工作区。",
      ),
      room_expired: t(
        "This share has expired.",
        "这次分享已经过期。",
      ),
      auth_failed: t(
        "This link is incomplete or does not belong to the current share.",
        "这条链接可能不完整，或不属于现在的这次分享。",
      ),
      invalid_hello: t(
        "The relay rejected this page's handshake.",
        "relay 不接受当前页面的握手。",
      ),
      invalid_frame: t("The relay rejected a connection frame.", "relay 拒绝了某个连接帧。"),
    };
    const text = Object.hasOwn(messages, code)
      ? messages[code]
      : t("The connection ended before the workspace opened.", "工作区打开前，连接已中止。");
    const title = code === "room_not_found" || code === "room_closed" || code === "room_expired"
      ? t("This share is no longer available", "这次分享已不可用")
      : code === "room_full"
        ? t("This workspace is full", "工作区连接数已满")
        : t("Could not connect to the workspace", "未能连接工作区");
    const hint = code === "room_not_found" || code === "room_closed" || code === "room_expired" || code === "auth_failed"
      ? t("Ask the host for a fresh link and open it in this browser.", "请让源电脑重新分享，再用当前浏览器打开新链接。")
      : t("Try again in a moment. If it persists, ask the host to check the share.", "稍后重试。如果仍无法连接，请让源电脑检查分享。");
    rejectConnection(title, text, hint);
  }

  function rejectConnection(title: string, text: string, hint = t(
    "Reopen the original share link or ask the host to start a new share.",
    "请重新打开原分享链接，或让源电脑重新分享。",
  )): void {
    clearHandshakeTimer();
    clearReconnectTimer();
    setConnection("error", t("Connection failed", "连接失败"));
    elements.overlay.classList.add("has-error");
    showOverlay(
      t("RELAY ERROR", "中转服务错误"),
      title,
      text,
      hint,
      true,
    );
    elements.reconnectStatus.textContent = t("Waiting for a manual retry", "等待手动重试");
    closeSocket();
  }

  function endWorkspace(reason: string): void {
    state.ended = true;
    state.ready = false;
    state.paused = true;
    clearReconnectTimer();
    clearHandshakeTimer();
    updateInputAvailability();
    elements.mobileInputUi.hidden = true;
    setConnection("ended", t("Workspace ended", "工作区已结束"));
    elements.overlay.classList.remove("has-error");
    showOverlay(
      t("WORKSPACE ENDED", "工作区已结束"),
      t("Workspace ended", "工作区已结束"),
      reason,
      t(
        "This link cannot reopen the old workspace. Sharing again creates a new room and new keys.",
        "这条链接不能重新打开旧工作区。重新分享会生成新的房间和密钥。",
      ),
      false,
    );
    elements.reconnectStatus.textContent = t("Ended", "已结束");
    elements.hostSize.textContent = "—";
    closeSocket();
  }

  function closeSocket(): void {
    const current = socket;
    socket = null;
    if (!current) {
      return;
    }
    current.onopen = null;
    current.onmessage = null;
    current.onclose = null;
    current.onerror = null;
    if (current.readyState === WebSocket.OPEN || current.readyState === WebSocket.CONNECTING) {
      current.close();
    }
  }

  function startHandshakeTimer(ws: WebSocket, timeout: number): void {
    clearHandshakeTimer();
    handshakeTimer = window.setTimeout(() => {
      if (socket === ws && !state.hasWorkspace) ws.close();
    }, timeout);
  }

  function clearHandshakeTimer(): void {
    if (handshakeTimer !== undefined) {
      window.clearTimeout(handshakeTimer);
      handshakeTimer = undefined;
    }
  }

  function clearReconnectTimer(): void {
    if (reconnectTimer !== undefined) {
      window.clearTimeout(reconnectTimer);
      reconnectTimer = undefined;
    }
  }

  function showToast(message: string, kind: "info" | "error" = "info", duration = 3_000): void {
    if (toastTimer !== undefined) {
      window.clearTimeout(toastTimer);
    }
    elements.toast.textContent = message;
    elements.toast.classList.toggle("is-error", kind === "error");
    elements.toast.classList.add("is-visible");
    toastTimer = window.setTimeout(() => {
      elements.toast.classList.remove("is-visible");
    }, duration);
  }

}

function compactViewer(): boolean {
  return window.matchMedia(
    "(max-width: 760px), (pointer: coarse), (max-height: 500px) and (orientation: landscape)",
  ).matches;
}

function viewerName(): string {
  const mobile =
    window.matchMedia("(pointer: coarse)").matches ||
    /Android|iPhone|iPad|iPod|Mobile/i.test(navigator.userAgent);
  return mobile ? t("Mobile browser", "手机浏览器") : t("Desktop browser", "桌面浏览器");
}
