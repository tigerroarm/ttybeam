package share

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tigerroarm/ttybeam/internal/crypto"
	"github.com/tigerroarm/ttybeam/internal/protocol"
	"github.com/tigerroarm/ttybeam/internal/relay"
	"github.com/tigerroarm/ttybeam/internal/ui"
	"github.com/tigerroarm/ttybeam/internal/wave"
)

const defaultWaveSnapshotBytes = 512 * 1024

type waveAttached struct {
	session  *workspaceSession
	backend  *streamBackend
	block    wave.Block
	closable bool
	pending  []wave.Event
	ready    bool
}

type waveBridge struct {
	cfg    Config
	opts   WaveConfig
	client *wave.Client
	host   *hostSession

	ctx    context.Context
	cancel context.CancelFunc

	mu        sync.Mutex
	attached  map[string]*waveAttached
	tabNames  map[string]string
	started   atomic.Bool
	remoteSeq int
	creating  int
	hostTabID string
	fatal     chan error
}

func RunWave(ctx context.Context, cfg Config, opts WaveConfig, streams Streams) error {
	if err := cfg.Normalize(); err != nil {
		return err
	}
	if streams.In == nil || streams.Out == nil {
		return fmt.Errorf("ttybeam: standard streams are unavailable")
	}
	if streams.Err == nil {
		streams.Err = streams.Out
	}
	token := strings.TrimSpace(os.Getenv("WAVETERM_JWT"))
	if token == "" {
		return localizedError(
			"Run this command inside a Wave terminal pane. WAVETERM_JWT was not found.",
			"请在 Wave 的终端面板里运行这个命令；没有找到 WAVETERM_JWT")
	}
	currentBlockID := strings.TrimSpace(os.Getenv("WAVETERM_BLOCKID"))
	if currentBlockID == "" {
		if claims, claimsErr := wave.ParseClaims(token); claimsErr == nil {
			currentBlockID = strings.TrimSpace(claims.BlockID)
		}
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	client, err := wave.Dial(runCtx, token)
	if err != nil {
		return err
	}
	defer client.Close()

	workspaceID := firstNonEmpty(opts.WorkspaceID, os.Getenv("WAVETERM_WORKSPACEID"))
	blocks, err := client.ListBlocks(runCtx, workspaceID)
	if err != nil {
		return localizedErrorf("could not read the Wave terminals: %w", "读取 Wave 终端失败: %w", err)
	}
	allBlocks := blocks
	workspaceID, blocks, err = resolveWaveWorkspace(blocks, workspaceID, currentBlockID)
	if err != nil {
		return err
	}

	excluded := make(map[string]bool, len(opts.Exclude)+1)
	for _, blockID := range opts.Exclude {
		if trimmed := strings.TrimSpace(blockID); trimmed != "" {
			excluded[trimmed] = true
		}
	}
	if currentBlockID == "" {
		return localizedError(
			"Could not identify the Wave pane running ttybeam attach. Sharing that pane would loop the viewer.",
			"无法确认正在运行 ttybeam attach 的 Wave 面板；分享该面板会让查看页形成循环")
	}
	excluded[currentBlockID] = true

	terminalBlocks := make([]wave.Block, 0, len(blocks))
	for _, block := range blocks {
		if !isTerminalBlock(block) || excluded[block.BlockID] {
			continue
		}
		terminalBlocks = append(terminalBlocks, block)
	}
	if len(terminalBlocks) == 0 {
		return localizedError(
			"This Wave workspace has no shareable terminals. Open another terminal pane or remove an --exclude value.",
			"这个 Wave 工作区里没有可分享的终端；先再开一个终端面板，或去掉 --exclude")
	}
	if len(terminalBlocks) > maxWorkspaceSessions {
		return localizedErrorf(
			"This workspace has %d terminals, above the %d-per-share limit. Exclude a few with --exclude and try again.",
			"当前有 %d 个终端，超过一次分享 %d 个的上限；可用 --exclude 排除几个后重试",
			len(terminalBlocks), maxWorkspaceSessions)
	}

	material, err := protocol.GenerateMaterial(cfg.Writable)
	if err != nil {
		return err
	}
	links, err := protocol.BuildLinks(cfg.ViewerURL, material.RoomID, material.OutSecret, material.InSecret)
	if err != nil {
		return err
	}
	codec, err := wire.NewCodec(material.OutSecret, material.InSecret, material.RoomID)
	if err != nil {
		return err
	}
	endpoints, err := relay.CandidateEndpoints(cfg.RelayURL, material.RoomID)
	if err != nil {
		return err
	}

	host := newHostSession(cfg, material, codec)
	bridge := &waveBridge{
		cfg:      cfg,
		opts:     opts,
		client:   client,
		host:     host,
		ctx:      runCtx,
		cancel:   cancel,
		attached: make(map[string]*waveAttached),
		tabNames: make(map[string]string),
		fatal:    make(chan error, 1),
	}
	bridge.tabNames = loadWaveTabNames(runCtx, client, terminalBlocks)
	bridge.hostTabID = firstNonEmpty(
		os.Getenv("WAVETERM_TABID"),
		tabIDForBlock(allBlocks, currentBlockID),
		terminalBlocks[0].TabID,
	)

	go bridge.eventLoop()
	for _, block := range terminalBlocks {
		if err := bridge.attachBlock(runCtx, block, false, false, false, 0, 0); err != nil {
			host.close()
			return err
		}
	}

	host.setCreateSessionCallback(bridge.createRemoteSession)
	endpoint, err := host.connectAny(runCtx, endpoints)
	if err != nil {
		host.close()
		return err
	}
	host.startWriter()
	defer host.close()
	host.startReader()
	bridge.startSessions()
	host.noteInitialGone()

	humanOut := io.Writer(streams.Out)
	outTTY := ptyIsTerminal(streams.Out)
	if cfg.JSON {
		humanOut = streams.Err
		outTTY = writerIsTerminal(streams.Err)
	}
	color := outTTY && os.Getenv("NO_COLOR") == ""

	if cfg.JSON {
		if err := writeWaveJSONSession(streams.Out, cfg, opts, material, links, endpoint, workspaceID, bridge.sessionTitles()); err != nil {
			return err
		}
	} else {
		sessionInfo := ui.WaveInfo{
			RoomID:        material.RoomID,
			HostName:      cfg.Name,
			WorkspaceID:   workspaceID,
			Relay:         cfg.RelayURL,
			URL:           links.Writable,
			ReadOnlyURL:   links.ReadOnly,
			WritableURL:   links.Writable,
			TTL:           cfg.TTL,
			Viewers:       0,
			Writable:      cfg.Writable,
			SessionTitles: bridge.sessionTitles(),
		}
		if err := ui.RenderWave(humanOut, sessionInfo, ui.Options{
			Color:  color,
			ShowQR: !cfg.NoQR && outTTY,
			Width:  terminalWidth(streams.Out),
		}); err != nil {
			return err
		}
	}

	host.setViewerCallback(func(viewers int) {
		if outTTY {
			ui.SetWindowTitle(humanOut, viewers, cfg.Writable)
		}
	})
	if outTTY {
		ui.SetWindowTitle(humanOut, 0, cfg.Writable)
		defer ui.RestoreWindowTitle(humanOut)
	}

	timer := time.NewTimer(time.Until(host.deadline()))
	defer timer.Stop()
	stopRequested := make(chan struct{}, 1)
	defer watchAttachShortcuts(runCtx, streams.In, stopRequested, func() {
		printShareLinks(humanOut, nil, links, cfg.Writable)
	}, host.RequestExtend)()
	exitCode := 0
	var reason string
	var runErr error

waveLoop:
	for {
		select {
		case <-runCtx.Done():
			exitCode = 130
			reason = text("received a stop signal", "收到结束信号")
			break waveLoop
		case <-stopRequested:
			reason = text("stopped from the host", "已从主机停止分享")
			break waveLoop
		case <-host.WorkspaceIdle():
			if !host.claimIdleShutdown() {
				continue
			}
			reason = text("no shared terminal remains", "已经没有仍在分享的终端")
			break waveLoop
		case <-timer.C:
			exitCode = 124
			reason = text("share expired", "有效期已到")
			break waveLoop
		case <-host.Extended():
			resetShareTimer(timer, host)
		case err := <-host.Errors():
			reconnectCtx, cancel := context.WithCancel(runCtx)
			result := make(chan error, 1)
			go func() { result <- host.reconnect(reconnectCtx, endpoints) }()
		waveReconnect:
			for {
				select {
				case <-runCtx.Done():
					cancel()
					<-result
					exitCode = 130
					reason = text("received a stop signal", "收到结束信号")
					break waveLoop
				case <-stopRequested:
					cancel()
					<-result
					reason = text("stopped from the host", "已从主机停止分享")
					break waveLoop
				case <-host.WorkspaceIdle():
					if !host.claimIdleShutdown() {
						continue waveReconnect
					}
					cancel()
					<-result
					reason = text("no shared terminal remains", "已经没有仍在分享的终端")
					break waveLoop
				case <-timer.C:
					cancel()
					<-result
					exitCode = 124
					reason = text("share expired", "有效期已到")
					break waveLoop
				case <-host.Extended():
					resetShareTimer(timer, host)
				case err := <-bridge.fatal:
					cancel()
					<-result
					runErr = err
					exitCode = 1
					reason = text("Wave connection failed", "Wave 连接异常")
					break waveLoop
				case reconnectErr := <-result:
					cancel()
					if reconnectErr != nil {
						runErr = err
						exitCode = 1
						reason = text("relay connection failed", "中继连接异常")
						break waveLoop
					}
					break waveReconnect
				}
			}
		case err := <-bridge.fatal:
			runErr = err
			exitCode = 1
			reason = text("Wave connection failed", "Wave 连接异常")
			break waveLoop
		}
	}

	host.finish(reason)
	if runErr != nil {
		return runErr
	}
	if exitCode != 0 {
		return &ExitError{Code: exitCode}
	}
	return nil
}

func (b *waveBridge) startSessions() {
	b.started.Store(true)
	b.mu.Lock()
	sessions := make([]*workspaceSession, 0, len(b.attached))
	for _, attached := range b.attached {
		sessions = append(sessions, attached.session)
	}
	b.mu.Unlock()
	for _, session := range sessions {
		go b.host.serveSession(session, nil)
	}
}

func (b *waveBridge) attachBlock(
	ctx context.Context,
	block wave.Block,
	closable bool,
	notify bool,
	resync bool,
	cols, rows int,
) error {
	b.mu.Lock()
	if _, exists := b.attached[block.BlockID]; exists {
		b.mu.Unlock()
		return nil
	}
	b.mu.Unlock()

	info, err := b.client.BlockInfo(ctx, block.BlockID)
	if err == nil && info.Block.RuntimeOpts != nil {
		if fallback := info.Block.RuntimeOpts.TermSize; fallback.Cols > 0 && fallback.Rows > 0 {
			cols, rows = fallback.Cols, fallback.Rows
		}
	}
	if cols <= 0 {
		cols = 120
	}
	if rows <= 0 {
		rows = 32
	}

	snapshotSize := b.opts.SnapshotSize
	if snapshotSize <= 0 {
		snapshotSize = defaultWaveSnapshotBytes
	}
	backend := newStreamBackend(
		func(data []byte) error {
			writeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			return b.client.ControllerInput(writeCtx, block.BlockID, data)
		},
		nil,
		b.terminateBlockCallback(block.BlockID, closable),
		nil,
	)
	title := b.titleForBlock(block)
	session, err := newExternalWorkspaceSession(title, backend, cols, rows, closable, "wave")
	if err != nil {
		return err
	}
	if err := b.host.addSession(session); err != nil {
		return err
	}

	attached := &waveAttached{session: session, backend: backend, block: block, closable: closable}
	b.mu.Lock()
	b.attached[block.BlockID] = attached
	b.mu.Unlock()

	if err := b.subscribeBlock(ctx, block.BlockID); err != nil {
		b.mu.Lock()
		delete(b.attached, block.BlockID)
		b.mu.Unlock()
		b.host.finishSession(session, 1)
		return localizedErrorf(
			"could not subscribe to Wave terminal %s: %w",
			"订阅 Wave 终端 %s 失败: %w",
			shortBlockID(block.BlockID), err)
	}
	_, snapshot, snapshotErr := b.client.DebugTerm(ctx, block.BlockID, snapshotSize)
	if snapshotErr != nil {
		b.mu.Lock()
		delete(b.attached, block.BlockID)
		b.mu.Unlock()
		b.host.finishSession(session, 1)
		return localizedErrorf(
			"could not read Wave terminal %s: %w",
			"读取 Wave 终端 %s 失败: %w",
			shortBlockID(block.BlockID), snapshotErr)
	}
	if len(snapshot) > 0 {
		session.ring.Write(snapshot)
	}
	b.mu.Lock()
	pending := attached.pending
	attached.pending = nil
	attached.ready = true
	b.mu.Unlock()
	for _, event := range pending {
		if event.Event == wave.EventBlockClose {
			b.handleEvent(event)
		}
	}

	if b.started.Load() {
		go b.host.serveSession(session, nil)
	}
	if notify {
		b.announceSession(session)
	}
	if resync {
		if err := b.client.ControllerResync(ctx, block.TabID, block.BlockID, cols, rows); err != nil {
			b.mu.Lock()
			delete(b.attached, block.BlockID)
			b.mu.Unlock()
			b.host.finishSession(session, 1)
			return localizedErrorf("could not start the Wave terminal: %w", "启动 Wave 终端失败: %w", err)
		}
	}
	return nil
}

func (b *waveBridge) subscribeBlock(ctx context.Context, blockID string) error {
	scopes := []string{"block:" + blockID}
	if err := b.client.Subscribe(ctx, wave.EventBlockFile, scopes); err != nil {
		return err
	}
	return b.client.Subscribe(ctx, wave.EventBlockClose, scopes)
}

func (b *waveBridge) terminateBlockCallback(blockID string, closable bool) func() error {
	if !closable {
		return nil
	}
	return func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return b.client.DeleteBlock(ctx, blockID)
	}
}

func (b *waveBridge) announceSession(session *workspaceSession) {
	b.host.streamMu.Lock()
	defer b.host.streamMu.Unlock()
	if b.host.viewers.Load() <= 0 || b.host.closed.Load() {
		return
	}
	if err := b.host.sendOutputJSONLocked(protocol.SessionEvent{
		T:       "session",
		Event:   "add",
		Session: sessionInfoPointer(session),
	}); err != nil {
		b.host.report(localizedErrorf("could not announce the new terminal: %w", "广播新终端失败: %w", err))
		return
	}
	if err := b.host.sendOutputJSONLocked(b.host.metaLocked(session)); err != nil {
		b.host.report(localizedErrorf("could not announce the new terminal metadata: %w", "广播新终端信息失败: %w", err))
		return
	}
	for _, snapshot := range protocol.SnapshotChunks(session.id, session.ring.Snapshot()) {
		if err := b.host.sendOutputJSONLocked(snapshot); err != nil {
			b.host.report(localizedErrorf("could not announce the new terminal snapshot: %w", "广播新终端快照失败: %w", err))
			return
		}
	}
}

func (b *waveBridge) createRemoteSession(cols, rows int) {
	b.mu.Lock()
	if len(b.attached)+b.creating >= maxWorkspaceSessions {
		b.mu.Unlock()
		b.host.sendSessionError(text(
			fmt.Sprintf("This workspace already has the maximum of %d terminals.", maxWorkspaceSessions),
			fmt.Sprintf("终端数量已达上限（最多 %d 个）。", maxWorkspaceSessions)))
		return
	}
	b.creating++
	b.remoteSeq++
	number := b.remoteSeq
	tabID := b.hostTabID
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.creating--
		b.mu.Unlock()
	}()
	if tabID == "" {
		b.host.sendSessionError(text(
			"No Wave tab is available for a new terminal.",
			"找不到可用的 Wave 标签页，无法新建终端。"))
		return
	}

	title := fmt.Sprintf(text("Remote terminal %d", "远程终端 %d"), number)
	blockID, err := b.client.CreateBlock(b.ctx, wave.CreateBlockRequest{
		TabID: tabID,
		Meta: map[string]any{
			"view":         "term",
			"controller":   "shell",
			"display:name": title,
		},
		Focused: true,
	})
	if err != nil {
		b.host.sendSessionError(text(
			fmt.Sprintf("Could not create a Wave terminal: %v", err),
			fmt.Sprintf("Wave 新建终端失败：%v", err)))
		return
	}
	block := wave.Block{
		WorkspaceID: "",
		TabID:       tabID,
		BlockID:     blockID,
		Meta: map[string]any{
			"view":         "term",
			"controller":   "shell",
			"display:name": title,
		},
	}
	if err := b.attachBlock(b.ctx, block, true, true, true, cols, rows); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = b.client.DeleteBlock(cleanupCtx, blockID)
		cancel()
		b.host.sendSessionError(text(
			fmt.Sprintf("Could not attach the new terminal: %v", err),
			fmt.Sprintf("接入新终端失败：%v", err)))
	}
}

func (b *waveBridge) eventLoop() {
	for {
		select {
		case <-b.ctx.Done():
			return
		case err := <-b.client.Errors():
			if err != nil {
				b.fail(err)
			}
			return
		case event, ok := <-b.client.Events():
			if !ok {
				b.fail(localizedError("the local Wave RPC connection closed", "本地 Wave RPC 连接已断开"))
				return
			}
			b.handleEvent(event)
		}
	}
}

func (b *waveBridge) handleEvent(event wave.Event) {
	switch event.Event {
	case wave.EventBlockFile:
		data, err := event.FileData()
		if err != nil || data.FileName != "term" {
			return
		}
		b.mu.Lock()
		attached := b.attached[data.ZoneID]
		if attached != nil && !attached.ready {
			attached.pending = append(attached.pending, event)
			b.mu.Unlock()
			return
		}
		b.mu.Unlock()
		if attached == nil {
			return
		}
		switch data.FileOp {
		case "append":
			if data.Data64 == "" {
				return
			}
			chunk, err := base64.StdEncoding.DecodeString(data.Data64)
			if err != nil {
				return
			}
			if !attached.backend.Push(chunk) {
				b.fail(localizedError(
					"Wave terminal output overflowed; the share stopped to avoid a corrupted replay",
					"Wave 终端输出积压，为避免回放损坏已结束分享"))
			}
		case "truncate":
			if !attached.backend.Push([]byte("\x1b[2J\x1b[H")) {
				b.fail(localizedError(
					"Wave terminal output overflowed; the share stopped to avoid a corrupted replay",
					"Wave 终端输出积压，为避免回放损坏已结束分享"))
			}
		}
	case wave.EventBlockClose:
		blockID := event.ClosedBlockID()
		if blockID == "" {
			return
		}
		b.mu.Lock()
		attached := b.attached[blockID]
		if attached != nil && !attached.ready {
			attached.pending = append(attached.pending, event)
			b.mu.Unlock()
			return
		}
		delete(b.attached, blockID)
		b.mu.Unlock()
		if attached != nil {
			attached.backend.Finish(0)
		}
	}
}

func (b *waveBridge) fail(err error) {
	select {
	case b.fatal <- err:
	default:
	}
}

func (b *waveBridge) sessionTitles() []string {
	b.host.streamMu.Lock()
	defer b.host.streamMu.Unlock()
	titles := make([]string, 0, len(b.host.order))
	for _, sid := range b.host.order {
		if session := b.host.sessions[sid]; session != nil && !session.closed {
			titles = append(titles, session.title)
		}
	}
	return titles
}

func (b *waveBridge) titleForBlock(block wave.Block) string {
	if title := block.Title(); title != "" {
		return title
	}
	tabName := b.tabNames[block.TabID]
	if tabName == "" {
		tabName = text("Wave terminal", "Wave 终端")
	}
	return fmt.Sprintf("%s · %s", tabName, shortBlockID(block.BlockID))
}

func loadWaveTabNames(ctx context.Context, client *wave.Client, blocks []wave.Block) map[string]string {
	result := make(map[string]string)
	index := 0
	for _, block := range blocks {
		if result[block.TabID] != "" || block.TabID == "" {
			continue
		}
		index++
		tab, err := client.GetTab(ctx, block.TabID)
		if err == nil && strings.TrimSpace(tab.Name) != "" {
			result[block.TabID] = strings.TrimSpace(tab.Name)
			continue
		}
		result[block.TabID] = fmt.Sprintf(text("Tab %d", "标签页 %d"), index)
	}
	return result
}

func isTerminalBlock(block wave.Block) bool {
	view := strings.ToLower(block.View())
	return view == "term" || view == "terminal"
}

func resolveWaveWorkspace(
	blocks []wave.Block,
	requestedWorkspaceID string,
	currentBlockID string,
) (string, []wave.Block, error) {
	requestedWorkspaceID = strings.TrimSpace(requestedWorkspaceID)
	if requestedWorkspaceID != "" {
		return requestedWorkspaceID, filterWaveBlocks(blocks, requestedWorkspaceID), nil
	}

	workspaceID := ""
	currentBlockID = strings.TrimSpace(currentBlockID)
	if currentBlockID != "" {
		for _, block := range blocks {
			if block.BlockID == currentBlockID {
				workspaceID = strings.TrimSpace(block.WorkspaceID)
				break
			}
		}
	}

	if workspaceID == "" {
		seen := make(map[string]bool)
		for _, block := range blocks {
			id := strings.TrimSpace(block.WorkspaceID)
			if id == "" {
				continue
			}
			seen[id] = true
			if workspaceID == "" {
				workspaceID = id
			}
		}
		if len(seen) > 1 {
			return "", nil, localizedError(
				"Wave did not identify a single workspace; pass --workspace explicitly.",
				"Wave 没有返回唯一的工作区；请用 --workspace 指定工作区")
		}
	}

	return workspaceID, filterWaveBlocks(blocks, workspaceID), nil
}

func filterWaveBlocks(blocks []wave.Block, workspaceID string) []wave.Block {
	if workspaceID == "" {
		return blocks
	}
	filtered := make([]wave.Block, 0, len(blocks))
	for _, block := range blocks {
		if block.WorkspaceID == "" || block.WorkspaceID == workspaceID {
			filtered = append(filtered, block)
		}
	}
	return filtered
}

func shortBlockID(blockID string) string {
	if len(blockID) <= 8 {
		return blockID
	}
	return blockID[:8]
}

func tabIDForBlock(blocks []wave.Block, blockID string) string {
	for _, block := range blocks {
		if block.BlockID == blockID {
			return block.TabID
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func writeWaveJSONSession(
	w io.Writer,
	cfg Config,
	opts WaveConfig,
	material protocol.Material,
	links protocol.Links,
	endpoint string,
	workspaceID string,
	titles []string,
) error {
	payload := struct {
		V           int      `json:"v"`
		Status      string   `json:"status"`
		Mode        string   `json:"mode"`
		Room        string   `json:"room"`
		Relay       string   `json:"relay"`
		URL         string   `json:"url"`
		ReadOnlyURL string   `json:"readonly_url"`
		WritableURL string   `json:"writable_url,omitempty"`
		Writable    bool     `json:"writable"`
		TTLSeconds  int      `json:"ttl_seconds"`
		Name        string   `json:"name"`
		WorkspaceID string   `json:"wave_workspace_id"`
		Sessions    []string `json:"wave_sessions"`
	}{
		V:           1,
		Status:      "ready",
		Mode:        "wave",
		Room:        material.RoomID,
		Relay:       endpoint,
		URL:         links.Writable,
		ReadOnlyURL: links.ReadOnly,
		WritableURL: links.Writable,
		Writable:    cfg.Writable,
		TTLSeconds:  int(cfg.TTL / time.Second),
		Name:        cfg.Name,
		WorkspaceID: workspaceID,
		Sessions:    titles,
	}
	if !cfg.Writable {
		payload.URL = links.ReadOnly
		payload.WritableURL = ""
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, string(encoded)); err != nil {
		return err
	}
	return nil
}

func RunWaveJoin(ctx context.Context, cfg WaveJoinConfig, streams Streams) error {
	if streams.In == nil || streams.Out == nil {
		return fmt.Errorf("ttybeam: standard streams are unavailable")
	}
	if streams.Err == nil {
		streams.Err = streams.Out
	}
	joinURL, err := waveEmbedJoinURL(cfg.URL)
	if err != nil {
		return err
	}
	token := strings.TrimSpace(os.Getenv("WAVETERM_JWT"))
	if token == "" {
		return localizedError(
			"Run this command inside a Wave terminal pane. WAVETERM_JWT was not found.",
			"请在 Wave 的终端面板里运行这个命令；没有找到 WAVETERM_JWT")
	}
	client, err := wave.Dial(ctx, token)
	if err != nil {
		return err
	}
	defer client.Close()

	tabID := strings.TrimSpace(os.Getenv("WAVETERM_TABID"))
	blockID := strings.TrimSpace(os.Getenv("WAVETERM_BLOCKID"))
	if blockID == "" {
		if claims, claimsErr := wave.ParseClaims(token); claimsErr == nil {
			blockID = strings.TrimSpace(claims.BlockID)
		}
	}
	if tabID == "" && blockID != "" {
		if info, infoErr := client.BlockInfo(ctx, blockID); infoErr == nil {
			tabID = info.TabID
		}
	}
	if tabID == "" {
		return localizedError(
			"Could not find the current Wave tab. Run this inside a Wave terminal pane or open a tab first.",
			"找不到当前 Wave 标签页；请在 Wave 的终端面板里运行，或先打开一个标签页")
	}

	targetAction := ""
	targetBlockID := ""
	switch strings.ToLower(strings.TrimSpace(cfg.Split)) {
	case "", "right", "splitright", "h":
		if blockID == "" {
			return localizedError(
				"Could not find the current Wave pane to split. Run this inside a Wave terminal pane.",
				"找不到当前 Wave 面板，无法分屏；请在 Wave 的终端面板里运行")
		}
		targetAction = "splitright"
		targetBlockID = blockID
	case "down", "splitdown", "v":
		if blockID == "" {
			return localizedError(
				"Could not find the current Wave pane to split. Run this inside a Wave terminal pane.",
				"找不到当前 Wave 面板，无法分屏；请在 Wave 的终端面板里运行")
		}
		targetAction = "splitdown"
		targetBlockID = blockID
	case "tab", "none":
	default:
		return localizedErrorf(
			"unsupported split mode %q; use right, down, or tab",
			"不支持的 split 方式 %q；可用 right、down 或 tab",
			cfg.Split)
	}

	newBlockID, err := client.CreateBlock(ctx, wave.CreateBlockRequest{
		TabID: tabID,
		Meta: map[string]any{
			"view":         "web",
			"url":          joinURL,
			"web:hidenav":  true,
			"display:name": "TTYBeam",
		},
		Focused:       true,
		TargetBlockID: targetBlockID,
		TargetAction:  targetAction,
	})
	if err != nil {
		return localizedErrorf("could not open TTYBeam in Wave: %w", "在 Wave 中打开 TTYBeam 失败: %w", err)
	}
	fmt.Fprintln(streams.Out, text(
		fmt.Sprintf("Opened TTYBeam pane %s in Wave.", shortBlockID(newBlockID)),
		fmt.Sprintf("已在 Wave 中打开 TTYBeam 面板 %s。", shortBlockID(newBlockID))))
	fmt.Fprintln(streams.Err, text(
		"Note: the full link is stored in the local Wave pane config and still grants terminal access.",
		"提示：完整链接会保存在 Wave 的本地面板配置里，它仍然是可以操作终端的凭据。"))
	return nil
}

func waveEmbedJoinURL(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return "", localizedError(
			"A full TTYBeam link is required (https://... or http://...).",
			"需要一个完整的 TTYBeam 链接（https://... 或 http://...）")
	}
	fragment, err := url.ParseQuery(parsed.Fragment)
	if err != nil || strings.TrimSpace(fragment.Get("k")) == "" {
		return "", localizedError(
			"The link has no terminal key. Use the full link printed by the source computer, including the part after #.",
			"链接里没有终端密钥。请使用发起端打印的完整链接，连同 # 后面的内容一起复制。")
	}
	query := parsed.Query()
	query.Set("embed", "wave")
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func ptyIsTerminal(file *os.File) bool {
	return writerIsTerminal(file)
}
