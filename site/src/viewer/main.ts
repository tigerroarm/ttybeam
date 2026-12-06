import { FitAddon } from "@xterm/addon-fit";
import { Terminal } from "@xterm/xterm";
import "@xterm/xterm/css/xterm.css";
import {
  SnapshotAssembler,
  buildInputFramePayload,
  buildViewerHello,
  decodeBase64,
  deriveSessionKeys,
  isViewerId,
  normalizeRelayUrl,
  openHostFrame,
  openOutputSequenceAccepted,
  parseViewerSession,
  sealInputFrame,
  sha256TextHex,
  splitUtf8Input,
  viewerURLWithoutFragment,
  type HostFrame,
  type ViewerSession,
} from "./protocol";

type ConnectionKind = "connecting" | "online" | "offline" | "error" | "ended";

interface ViewerState {
  ready: boolean;
  ended: boolean;
  hasHostMeta: boolean;
  hostAllowsInput: boolean;
  paused: boolean;
}

const reconnectDelays = [3_000, 5_000, 8_000, 13_000, 20_000];
const quickKeyValues: Record<string, string> = {
  esc: "\u001b",
  tab: "\t",
  "ctrl-c": "\u0003",
  left: "\u001b[D",
  up: "\u001b[A",
  down: "\u001b[B",
  right: "\u001b[C",
};

const sessionErrorCopy = {
  missing_room: {
    title: "链接缺少房间",
    text: "请重新复制 host 给出的完整 viewer 链接，路径应当包含 /t/<room>。",
  },
  missing_key: {
    title: "链接缺少密钥",
    text: "请重新打开 host 给出的完整原链接。浏览器读取 #k=… 后会立即从地址栏移除片段，刷新页面无法恢复密钥。",
  },
  invalid_room: {
    title: "房间标识无效",
    text: "这个链接的房间部分格式不正确。请回到 host 重新生成分享链接。",
  },
  invalid_key: {
    title: "终端密钥格式无效",
    text: "密钥被截断或改动过。请重新打开 host 输出的原链接，不要手工修改 # 后的内容。",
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
  terminalMount: byId<HTMLDivElement>("terminalMount"),
  terminalShell: byId<HTMLElement>("terminalShell"),
  sessionTitle: byId<HTMLElement>("sessionTitle"),
  hostSize: byId<HTMLElement>("hostSize"),
  overlay: byId<HTMLElement>("connectionOverlay"),
  overlayKicker: byId<HTMLElement>("overlayKicker"),
  overlayTitle: byId<HTMLElement>("overlayTitle"),
  overlayText: byId<HTMLElement>("overlayText"),
  overlayHint: byId<HTMLElement>("overlayHint"),
  retryButton: byId<HTMLButtonElement>("retryButton"),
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

startViewer();

function startViewer(): void {
  const sessionResult = parseViewerSession(
    window.location.pathname,
    window.location.search,
    window.location.hash,
  );

  if (window.location.hash) {
    try {
      window.history.replaceState(
        null,
        "",
        viewerURLWithoutFragment(window.location.pathname, window.location.search),
      );
    } catch {
      // 旧浏览器或受限 WebView 可能拒绝历史记录替换；密钥仍不会发给服务器。
    }
  }

  if (!sessionResult.ok) {
    renderSessionError(sessionResult.error);
    return;
  }

  void boot(sessionResult.session).catch((error: unknown) => {
    const message = error instanceof Error ? error.message : "未知错误";
    renderFatal(
      "viewer 启动失败",
      "浏览器无法初始化加密终端会话。",
      message === "missing_relay_url"
        ? "部署时请先在 config.js 中设置 window.TTYBEAM_RELAY。"
        : "请重新打开 host 给出的原链接；如果问题持续，检查浏览器是否支持 WebCrypto 与 WebSocket。",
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

function applyPermissionUI(writable: boolean): void {
  elements.app.dataset.mode = writable ? "write" : "read";
  elements.permissionBadge.hidden = writable;
  elements.permissionBadgeWrite.hidden = !writable;
  elements.writeWarning.hidden = !writable;
  elements.mobileInputUi.hidden = !writable;
}

function renderSessionError(error: keyof typeof sessionErrorCopy): void {
  const copy = sessionErrorCopy[error];
  applyPermissionUI(false);
  elements.roomId.textContent = "无效链接";
  elements.sessionTitle.textContent = "无法打开会话";
  elements.hostSize.textContent = "—";
  elements.reconnectStatus.textContent = "未连接";
  elements.secureContextLabel.textContent = "密钥不会发送给页面服务器 · 刷新需重新打开原链接";
  setConnection("error", "链接无效");
  showOverlay("LINK ERROR", copy.title, copy.text, "请从 host 重新获取链接。", false);
  elements.overlay.classList.add("has-error");
  document.title = "链接无效 · TTYBeam Viewer";
}

function renderFatal(title: string, text: string, hint: string): void {
  applyPermissionUI(false);
  elements.mobileInputUi.hidden = true;
  setConnection("error", "无法连接");
  showOverlay("VIEWER ERROR", title, text, hint, false);
  elements.overlay.classList.add("has-error");
  elements.reconnectStatus.textContent = "已停止连接";
  elements.hostSize.textContent = "—";
  document.title = "连接错误 · TTYBeam Viewer";
}

async function boot(session: ViewerSession): Promise<void> {
  if (!globalThis.crypto?.subtle) {
    throw new Error("webcrypto_unavailable");
  }

  if (!window.isSecureContext) {
    showToast("当前页面不是安全上下文，浏览器可能禁用 WebCrypto。", "error");
  }

  const writable = session.mode === "write";
  applyPermissionUI(writable);
  elements.roomId.textContent = session.roomId;
  elements.roomId.title = session.roomId;
  document.title = `${writable ? "协作" : "只读"}终端 · TTYBeam Viewer`;

  const configuredRelay = window.TTYBEAM_RELAY || import.meta.env.VITE_RELAY_URL || "";
  const relayUrl = normalizeRelayUrl(configuredRelay, session.roomId);
  const [authHex, keys] = await Promise.all([
    sha256TextHex(session.outSecret),
    deriveSessionKeys(session.outSecret, session.inSecret, session.roomId),
  ]);

  const compactViewport = window.matchMedia("(max-width: 760px)").matches;
  const defaultFontSize = compactViewport ? 11.5 : 13.5;
  let activeFontSize = defaultFontSize;
  const terminal = new Terminal({
    allowTransparency: true,
    convertEol: false,
    cursorBlink: true,
    cursorStyle: "bar",
    disableStdin: !writable,
    fontFamily:
      'ui-monospace, "SFMono-Regular", "Cascadia Code", "Roboto Mono", Menlo, Consolas, "Liberation Mono", monospace',
    fontSize: defaultFontSize,
    fontWeight: "400",
    fontWeightBold: "600",
    letterSpacing: 0,
    lineHeight: 1.28,
    minimumContrastRatio: 4.5,
    rightClickSelectsWord: true,
    scrollback: 5_000,
    smoothScrollDuration: 90,
    theme: {
      background: "#080d0b",
      foreground: "#d4e3da",
      cursor: "#7cffb2",
      cursorAccent: "#07100b",
      selectionBackground: "#24523a",
      selectionForeground: "#f4fff7",
      black: "#07100b",
      red: "#ff8585",
      green: "#7cffb2",
      yellow: "#ffb86b",
      blue: "#64d8ff",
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
  terminal.open(elements.terminalMount);
  fitTerminalLocally();

  terminal.parser.registerOscHandler(52, () => {
    showToast("已拦截 OSC 52 剪贴板写入。请只在信任的终端中手动选择并复制。", "error", 5_500);
    return true;
  });

  const state: ViewerState = {
    ready: false,
    ended: false,
    hasHostMeta: false,
    hostAllowsInput: true,
    paused: false,
  };
  const snapshotAssembler = new SnapshotAssembler();
  let socket: WebSocket | null = null;
  let handshakeTimer: number | undefined;
  let reconnectTimer: number | undefined;
  let toastTimer: number | undefined;
  let reconnectAttempt = 0;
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

  applyPermissionUI(writable);
  updateInputAvailability();
  wireCopySelection();
  wireQuickKeys();
  wireImeComposer();

  elements.retryButton.addEventListener("click", () => {
    reconnectAttempt = 0;
    state.paused = false;
    lastOutputSeq = null;
    connect();
  });

  window.addEventListener("online", () => {
    if (!state.ready && !state.ended && !state.paused) {
      clearReconnectTimer();
      connect();
    }
  });

  let resizeFrame = 0;
  window.addEventListener("resize", () => {
    window.cancelAnimationFrame(resizeFrame);
    resizeFrame = window.requestAnimationFrame(() => {
      if (!state.hasHostMeta) {
        fitTerminalLocally();
      }
      scheduleTerminalFit();
    });
  });

  terminal.onSelectionChange(() => {
    const hasSelection = terminal.hasSelection();
    elements.copySelection.toggleAttribute("data-ready", hasSelection);
    elements.copySelection.setAttribute("aria-disabled", String(!hasSelection));
  });

  terminal.onData((data) => {
    queueInput(data);
  });

  if (!window.matchMedia("(pointer: coarse)").matches) {
    terminal.focus();
  }

  scheduleTerminalFit();
  connect();

  function fitTerminalLocally(): void {
    if (elements.terminalMount.clientWidth <= 0 || elements.terminalMount.clientHeight <= 0) {
      return;
    }
    try {
      fitAddon.fit();
    } catch {
      // The host dimensions remain authoritative; this only affects the local viewport.
    }
  }

  function scheduleTerminalFit(): void {
    window.cancelAnimationFrame(fitFrame);
    fitFrame = window.requestAnimationFrame(applyTerminalFit);
  }

  function applyTerminalFit(): void {
    const screen = elements.terminalMount.querySelector<HTMLElement>(".xterm-screen");
    if (!screen || elements.terminalMount.clientWidth <= 0) {
      return;
    }

    if (!window.matchMedia("(max-width: 760px)").matches) {
      if (activeFontSize !== 13.5) {
        activeFontSize = 13.5;
        terminal.options.fontSize = activeFontSize;
      }
      return;
    }

    const availableWidth = Math.max(0, elements.terminalMount.clientWidth - 12);
    const screenWidth = screen.offsetWidth;
    if (availableWidth <= 0 || screenWidth <= 0) {
      return;
    }

    let nextFontSize = activeFontSize;
    if (screenWidth > availableWidth) {
      nextFontSize = Math.max(
        6,
        Math.floor(((activeFontSize * availableWidth) / screenWidth) * 10) / 10,
      );
    } else if (activeFontSize < 11.5 && screenWidth < availableWidth * 0.95) {
      nextFontSize = Math.min(
        11.5,
        Math.floor(((activeFontSize * availableWidth * 0.98) / screenWidth) * 10) / 10,
      );
    }

    if (Math.abs(nextFontSize - activeFontSize) >= 0.1) {
      activeFontSize = nextFontSize;
      terminal.options.fontSize = activeFontSize;
    }
  }

  function hideOverlay(): void {
    elements.overlay.classList.add("is-hidden");
  }

  function canSendInput(): boolean {
    return (
      writable &&
      state.ready &&
      !state.ended &&
      state.hostAllowsInput &&
      socket?.readyState === WebSocket.OPEN &&
      Boolean(keys.inputKey)
    );
  }

  function updateInputAvailability(): void {
    const available = canSendInput();
    for (const button of elements.quickKeys.querySelectorAll<HTMLButtonElement>("button")) {
      button.disabled = !available;
    }
    elements.imeSend.disabled = !available;
    elements.imeSendEnter.disabled = !available;
    elements.imeNewline.disabled = !available;
    elements.terminalShell.dataset.input = available ? "enabled" : "disabled";
  }

  function connect(): void {
    if (state.ended) {
      return;
    }

    clearReconnectTimer();
    clearHandshakeTimer();
    closeSocket();
    snapshotAssembler.reset();
    connectGeneration += 1;
    const generation = connectGeneration;
    viewerId = null;
    nextInputSeq = 0n;
    state.ready = false;
    state.hasHostMeta = false;
    state.hostAllowsInput = true;
    decryptFailureShown = false;
    updateInputAvailability();
    setConnection("connecting", "正在连接");
    elements.reconnectStatus.textContent = "正在建立 WebSocket";
    showOverlay(
      "SECURE SESSION",
      "正在连接…",
      "正在建立加密 WebSocket，并等待 host 确认房间。",
      "密钥只保留在当前页面内存中，不会发送给页面服务器；刷新需重新打开原链接。",
      false,
    );

    const ws = new WebSocket(relayUrl);
    socket = ws;
    ws.binaryType = "arraybuffer";

    handshakeTimer = window.setTimeout(() => {
      if (generation !== connectGeneration || socket !== ws || state.ready) {
        return;
      }
      ws.close();
    }, 8_000);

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
          showToast("终端帧处理失败，已忽略该帧。", "error");
        });
    };

    ws.onclose = () => {
      clearHandshakeTimer();
      if (generation !== connectGeneration || socket !== ws) {
        return;
      }
      socket = null;
      state.ready = false;
      updateInputAvailability();
      if (state.ended) {
        return;
      }
      if (state.paused) {
        setConnection("error", "连接已暂停");
        elements.reconnectStatus.textContent = "等待手动重试";
        return;
      }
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
        showToast("收到重复的 relay ready，已忽略。", "error", 5_000);
        return;
      }
      if (
        message.v !== 1 ||
        message.role !== "viewer" ||
        message.room !== session.roomId
      ) {
        state.paused = true;
        rejectConnection("relay ready 不匹配", "请检查 relay 版本、房间与 viewer 协议是否一致。");
        return;
      }
      const assignedViewerId = typeof message.viewer_id === "string" ? message.viewer_id : "";
      if (!isViewerId(assignedViewerId)) {
        state.paused = true;
        rejectConnection(
          "relay 未分配有效 viewer_id",
          "relay 与 viewer 协议版本可能不一致。请更新 relay 后重新打开原链接。",
        );
        return;
      }
      viewerId = assignedViewerId;
      nextInputSeq = 0n;
      state.ready = true;
      reconnectAttempt = 0;
      clearHandshakeTimer();
      setConnection("online", writable ? "已连接 · 协作" : "已连接 · 只读");
      elements.reconnectStatus.textContent = "已连接 · 等待终端数据";
      showOverlay(
        "SESSION READY",
        "已连接，等待终端…",
        "host 已确认会话。正在接收加密的 meta、回放分片与实时输出。",
        writable ? "输入已启用。可写链接等同于把当前 shell 权限交给对方。" : "只读链接不会发送输入帧。",
        false,
      );
      updateInputAvailability();
      return;
    }

    if (message.t === "peer") {
      const name = typeof message.name === "string" && message.name ? message.name : "新的浏览器";
      if (message.event === "join") {
        showToast(`${name} 已加入房间`);
      } else if (message.event === "leave") {
        showToast(`${name} 已离开房间`);
      }
      return;
    }

    if (message.t === "error") {
      const code = typeof message.code === "string" ? message.code : "unknown";
      const serverMessage = typeof message.message === "string" ? message.message : "";
      pauseForRelayError(code, serverMessage);
    }
  }

  async function processHostFrame(binary: Uint8Array, generation: number): Promise<void> {
    const assignedViewerId = viewerId;
    if (!assignedViewerId) {
      return;
    }

    let opened;
    try {
      opened = await openHostFrame(
        keys.outputKey,
        binary,
        session.roomId,
        assignedViewerId,
      );
    } catch (error) {
      if (error instanceof Error && error.message === "unexpected_target") {
        const now = Date.now();
        if (now - staleOutputWarningAt >= 2_000) {
          staleOutputWarningAt = now;
          showToast("收到目标不匹配的定向帧，已忽略。", "error", 5_000);
        }
        return;
      }
      if (!decryptFailureShown) {
        decryptFailureShown = true;
        showToast("收到无法解密的终端帧。链接可能不完整，或 host 使用了不同协议版本。", "error", 6_000);
      }
      return;
    }

    const anchorRequired = !state.hasHostMeta && (!opened.targeted || opened.payload.t !== "meta");
    if (
      generation !== connectGeneration ||
      viewerId !== assignedViewerId ||
      anchorRequired ||
      !openOutputSequenceAccepted(lastOutputSeq, opened.seq)
    ) {
      if (
        generation === connectGeneration &&
        viewerId === assignedViewerId
      ) {
        const now = Date.now();
        if (now - staleOutputWarningAt >= 2_000) {
          staleOutputWarningAt = now;
          showToast(
            anchorRequired
              ? "新连接的首帧不是 host 定向 meta，已丢弃。"
              : "收到旧输出帧，已按全局序号丢弃。",
            "error",
            5_000,
          );
        }
      }
      return;
    }
    lastOutputSeq = opened.seq;
    const payload: HostFrame = opened.payload;

    if (!elements.overlay.classList.contains("is-hidden")) {
      hideOverlay();
    }

    if (payload.t === "meta") {
      const cols = Number(payload.cols);
      const rows = Number(payload.rows);
      if (!Number.isInteger(cols) || !Number.isInteger(rows) || cols < 10 || rows < 3) {
        showToast("host 发送了无效的终端尺寸，已保持本地显示。", "error");
        return;
      }

      state.hasHostMeta = true;
      state.hostAllowsInput = payload.writable !== false;
      // The host PTY is the single source of truth. No viewer resize frame exists in v1.
      terminal.resize(cols, rows);
      scheduleTerminalFit();
      elements.hostSize.textContent = `${cols} × ${rows} · host`;
      if (typeof payload.title === "string" && payload.title.trim()) {
        const title = payload.title.trim().slice(0, 160);
        elements.sessionTitle.textContent = title;
        document.title = `${title} · TTYBeam`;
      }
      elements.reconnectStatus.textContent =
        payload.ttl && Number(payload.ttl) > 0 ? `会话剩余约 ${Math.ceil(Number(payload.ttl) / 60)} 分钟` : "实时连接";
      if (writable && !state.hostAllowsInput) {
        showToast("host 没有为当前会话开放输入权限。", "error");
      }
      updateInputAvailability();
      return;
    }

    if (payload.t === "snapshot") {
      const result = snapshotAssembler.accept(payload);
      if (result.kind === "ignored") {
        showSnapshotWarning(result.reason, result.seq, result.expectedSeq);
        return;
      }

      if (result.seq === 0) {
        terminal.reset();
      }
      if (result.bytes.byteLength > 0) {
        await writeTerminal(result.bytes);
      }
      if (result.kind === "complete") {
        elements.reconnectStatus.textContent = "回放完成 · 实时输出";
      }
      return;
    }

    if (payload.t === "term") {
      if (typeof payload.d !== "string") {
        return;
      }
      const bytes = decodeBase64(payload.d);
      if (bytes.byteLength > 0) {
        await writeTerminal(bytes);
      }
      return;
    }

    if (payload.t === "exit") {
      endSession(typeof payload.code === "number" ? payload.code : null);
    }
  }

  function writeTerminal(bytes: Uint8Array): Promise<void> {
    return new Promise((resolve) => {
      terminal.write(bytes, resolve);
    });
  }

  function showSnapshotWarning(
    reason: "duplicate" | "out_of_order" | "too_many_chunks" | "invalid",
    seq: number,
    expectedSeq: number,
  ): void {
    const now = Date.now();
    if (now - snapshotWarningAt < 1_200) {
      return;
    }
    snapshotWarningAt = now;

    const copy = {
      duplicate: `回放分片 #${seq} 重复，已忽略。可继续接收。`,
      out_of_order: `回放分片乱序（收到 #${seq}，等待 #${expectedSeq}），已忽略。可重试连接恢复回放。`,
      too_many_chunks: "回放超过 128 片，已停止拼接。实时输出不受影响；可重试连接恢复。",
      invalid: "回放分片格式无效，已忽略。请重新连接恢复屏幕。",
    } as const;
    showToast(copy[reason], "error", 5_500);
    elements.reconnectStatus.textContent = "回放分片异常 · 可重试";
  }

  function queueInput(text: string): void {
    if (!text) {
      return;
    }
    if (!canSendInput() || !keys.inputKey) {
      showToast(
        state.ready ? "当前会话没有输入权限。" : "尚未连接，输入没有发送。",
        "error",
      );
      return;
    }

    const chunks = splitUtf8Input(text);
    const generation = connectGeneration;
    const connectionViewerId = viewerId;
    const connectionSocket = socket;

    inputQueue = inputQueue
      .then(async () => {
        if (
          !canSendInput() ||
          !keys.inputKey ||
          !connectionSocket ||
          !connectionViewerId ||
          connectionSocket.readyState !== WebSocket.OPEN
        ) {
          return;
        }

        for (const chunk of chunks) {
          if (
            generation !== connectGeneration ||
            viewerId !== connectionViewerId ||
            socket !== connectionSocket ||
            !canSendInput() ||
            !keys.inputKey ||
            connectionSocket.readyState !== WebSocket.OPEN
          ) {
            return;
          }

          const seq = nextInputSeq;
          const frame = await sealInputFrame(
            keys.inputKey,
            buildInputFramePayload(chunk),
            session.roomId,
            connectionViewerId,
            seq,
          );
          if (
            generation !== connectGeneration ||
            viewerId !== connectionViewerId ||
            socket !== connectionSocket ||
            connectionSocket.readyState !== WebSocket.OPEN
          ) {
            return;
          }
          connectionSocket.send(frame);
          nextInputSeq = seq + 1n;
        }
      })
      .catch(() => {
        showToast("输入加密失败，本次按键未发送。", "error");
      });
  }

  function sendQuickText(text: string): void {
    if (!canSendInput()) {
      showToast("当前为只读或尚未连接，不能发送输入。", "error");
      return;
    }
    queueInput(text);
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
        if (key && quickKeyValues[key]) {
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
      terminal.focus();
    }
  }

  function wireImeComposer(): void {
    elements.imeTrigger.addEventListener("click", openImeComposer);
    elements.imeClose.addEventListener("click", closeImeComposer);

    elements.imeInput.addEventListener("compositionstart", () => {
      composingIme = true;
      elements.imeCompositionHint.textContent = "输入法组合中…";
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

  function sendImeText(withEnter: boolean): void {
    const text = elements.imeInput.value;
    if (!text) {
      return;
    }
    if (!canSendInput()) {
      showToast("当前没有可用的输入通道，文本未发送。", "error");
      return;
    }
    queueInput(text + (withEnter ? "\r" : ""));
    elements.imeInput.value = "";
    elements.imeInput.focus();
  }

  function wireCopySelection(): void {
    elements.copySelection.setAttribute("aria-disabled", "true");
    elements.copySelection.addEventListener("click", async () => {
      const selection = terminal.getSelection();
      if (!selection) {
        showToast("先在终端中选中文字，再点复制。");
        return;
      }
      try {
        await navigator.clipboard.writeText(selection);
        showToast(`已复制 ${selection.length} 个字符`);
      } catch {
        showToast("浏览器没有授予剪贴板权限。请使用系统选择菜单复制。", "error");
      }
    });
  }

  function scheduleReconnect(): void {
    const delay = reconnectDelays[Math.min(reconnectAttempt, reconnectDelays.length - 1)];
    reconnectAttempt += 1;
    setConnection("offline", "连接已断开");
    updateInputAvailability();
    elements.overlay.classList.remove("has-error");
    showOverlay(
      "CONNECTION LOST",
      "连接已断开",
      "主机可能结束了会话，或网络暂时中断。保持此页打开，viewer 会自动重连。",
      "若 host 已退出，这个链接不会恢复。若只是网络波动，重连后会重新接收 meta 和最近的 PTY 回放。",
      true,
    );
    elements.reconnectStatus.textContent = `${Math.round(delay / 1_000)} 秒后重连`;
    clearReconnectTimer();
    reconnectTimer = window.setTimeout(connect, delay);
  }

  function pauseForRelayError(code: string, serverMessage: string): void {
    state.ready = false;
    state.paused = true;
    updateInputAvailability();
    const messages: Record<string, string> = {
      room_full: "这个房间的 viewer 已满（协议上限 8 个）。",
      room_not_found: "relay 上找不到这个房间，host 可能已经结束分享。",
      auth_failed: "relay 拒绝了认证哈希。链接可能损坏或来自另一场会话。",
      invalid_hello: "relay 不接受当前 viewer 握手。",
      invalid_frame: "relay 拒绝了某个连接帧。",
    };
    const text = messages[code] ?? (serverMessage || "relay 返回了一个无法识别的错误。");
    rejectConnection(`relay 错误 · ${code}`, text);
  }

  function rejectConnection(title: string, text: string): void {
    setConnection("error", "连接失败");
    elements.overlay.classList.add("has-error");
    showOverlay("RELAY ERROR", title, text, "检查 relay 地址或稍后重试。", true);
    elements.reconnectStatus.textContent = "等待手动重试";
    closeSocket();
  }

  function endSession(exitCode: number | null): void {
    state.ended = true;
    state.ready = false;
    state.paused = true;
    clearReconnectTimer();
    clearHandshakeTimer();
    updateInputAvailability();
    elements.mobileInputUi.hidden = true;
    setConnection("ended", "会话已结束");
    elements.overlay.classList.remove("has-error");
    showOverlay(
      "SESSION ENDED",
      "会话已结束",
      exitCode === null ? "host 的 shell 已退出，或分享被主动关闭。" : `host 的 shell 已退出（code ${exitCode}）。`,
      "这个链接不能重新打开旧会话。重新分享会生成新的房间和密钥。",
      false,
    );
    elements.reconnectStatus.textContent = "已结束";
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

function viewerName(): string {
  const mobile =
    window.matchMedia("(pointer: coarse)").matches ||
    /Android|iPhone|iPad|iPod|Mobile/i.test(navigator.userAgent);
  return mobile ? "手机浏览器" : "桌面浏览器";
}
