package share

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/tigerroarm/ttybeam/internal/crypto"
	"github.com/tigerroarm/ttybeam/internal/protocol"
	"github.com/tigerroarm/ttybeam/internal/relay"
	"github.com/tigerroarm/ttybeam/internal/ui"
)

const defaultTmuxSnapshotBytes = 512 * 1024

type tmuxPane struct {
	id      string
	cols    int
	rows    int
	piped   bool
	title   string
	command string
}

type tmuxAttached struct {
	pane    tmuxPane
	session *workspaceSession
	backend *streamBackend
	fifo    string
	file    *os.File
	created bool
}

type tmuxBridge struct {
	cfg      Config
	opts     WaveConfig
	host     *hostSession
	window   string
	selfPane string
	tempDir  string

	mu       sync.Mutex
	attached map[string]*tmuxAttached
	creating int
}

func RunTmux(ctx context.Context, cfg Config, opts WaveConfig, streams Streams) error {
	if err := cfg.Normalize(); err != nil {
		return err
	}
	if streams.In == nil || streams.Out == nil {
		return fmt.Errorf("ttybeam: standard streams are unavailable")
	}
	if streams.Err == nil {
		streams.Err = streams.Out
	}
	if strings.TrimSpace(os.Getenv("TMUX")) == "" {
		return localizedError(
			"Run ttybeam attach inside tmux, or inside a Wave terminal pane.",
			"请在 tmux 里运行 ttybeam attach，或者在 Wave 的终端面板里运行。")
	}
	selfPane := strings.TrimSpace(os.Getenv("TMUX_PANE"))
	if !validTmuxPaneID(selfPane) {
		return localizedError(
			"Could not identify the tmux pane running ttybeam attach. Sharing that pane would loop the viewer.",
			"无法确认正在运行 ttybeam attach 的 tmux 面板；分享该面板会让查看页形成循环")
	}

	panes, err := listTmuxPanes(ctx, "")
	if err != nil {
		return err
	}
	window := ""
	for _, pane := range panes {
		if pane.id == selfPane {
			window = pane.window
			break
		}
	}
	if window == "" {
		return localizedError("could not find the tmux window running ttybeam attach", "找不到正在运行 ttybeam attach 的 tmux 窗口")
	}
	panes, err = listTmuxPanes(ctx, window)
	if err != nil {
		return err
	}

	excluded := map[string]bool{selfPane: true}
	for _, paneID := range opts.Exclude {
		if trimmed := strings.TrimSpace(paneID); trimmed != "" {
			excluded[trimmed] = true
		}
	}
	selected := make([]tmuxPane, 0, len(panes))
	for _, pane := range panes {
		if excluded[pane.id] {
			continue
		}
		if pane.piped {
			return localizedErrorf(
				"tmux pane %s is already piped; stop that pipe and try again",
				"tmux 面板 %s 已经在输出管道中；先停掉那个管道再试",
				pane.id)
		}
		selected = append(selected, pane.tmuxPane)
	}
	if len(selected) == 0 {
		return localizedError(
			"This tmux window has no other pane to share. Open another pane, then run ttybeam attach from a helper pane.",
			"这个 tmux 窗口里没有别的面板可分享。先再开一个面板，然后在辅助面板里运行 ttybeam attach。")
	}
	if len(selected) > maxWorkspaceSessions {
		return localizedErrorf(
			"This window has %d terminals, above the %d-per-share limit. Exclude a few with --exclude and try again.",
			"当前有 %d 个终端，超过一次分享 %d 个的上限；可用 --exclude 排除几个后重试",
			len(selected), maxWorkspaceSessions)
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

	tempDir, err := os.MkdirTemp("", "ttybeam-tmux-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempDir)

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	host := newHostSession(cfg, material, codec)
	bridge := &tmuxBridge{
		cfg:      cfg,
		opts:     opts,
		host:     host,
		window:   window,
		selfPane: selfPane,
		tempDir:  tempDir,
		attached: make(map[string]*tmuxAttached),
	}
	defer bridge.closeAll()

	for _, pane := range selected {
		if err := bridge.attachPane(runCtx, pane, false); err != nil {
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
	go bridge.watchPanes(runCtx)

	humanOut := io.Writer(streams.Out)
	outTTY := ptyIsTerminal(streams.Out)
	if cfg.JSON {
		humanOut = streams.Err
		outTTY = writerIsTerminal(streams.Err)
	}
	color := outTTY && os.Getenv("NO_COLOR") == ""
	titles := bridge.sessionTitles()
	if cfg.JSON {
		if err := writeWaveJSONSession(streams.Out, cfg, opts, material, links, endpoint, window, titles); err != nil {
			return err
		}
	} else {
		primary := links.ReadOnly
		if cfg.Writable {
			primary = links.Writable
		}
		if err := ui.RenderWave(humanOut, ui.WaveInfo{
			Kind:          "tmux",
			RoomID:        material.RoomID,
			HostName:      cfg.Name,
			WorkspaceID:   window,
			Relay:         cfg.RelayURL,
			URL:           primary,
			ReadOnlyURL:   links.ReadOnly,
			WritableURL:   links.Writable,
			TTL:           cfg.TTL,
			Writable:      cfg.Writable,
			SessionTitles: titles,
		}, ui.Options{
			Color:  color,
			ShowQR: !cfg.NoQR && outTTY,
			Width:  terminalWidth(streams.Out),
		}); err != nil {
			return err
		}
	}

	if outTTY {
		host.setViewerCallback(func(viewers int) {
			ui.SetWindowTitle(humanOut, viewers, cfg.Writable)
		})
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

loop:
	for {
		select {
		case <-runCtx.Done():
			exitCode = 130
			reason = text("received a stop signal", "收到结束信号")
			break loop
		case <-stopRequested:
			reason = text("stopped from the host", "已从主机停止分享")
			break loop
		case <-host.WorkspaceIdle():
			if !host.claimIdleShutdown() {
				continue
			}
			reason = text("no shared terminal remains", "已经没有仍在分享的终端")
			break loop
		case <-timer.C:
			exitCode = 124
			reason = text("share expired", "有效期已到")
			break loop
		case <-host.Extended():
			resetShareTimer(timer, host)
		case err := <-host.Errors():
			reconnectCtx, reconnectCancel := context.WithCancel(runCtx)
			result := make(chan error, 1)
			go func() { result <- host.reconnect(reconnectCtx, endpoints) }()
		tmuxReconnect:
			for {
				select {
				case <-runCtx.Done():
					reconnectCancel()
					<-result
					exitCode = 130
					reason = text("received a stop signal", "收到结束信号")
					break loop
				case <-stopRequested:
					reconnectCancel()
					<-result
					reason = text("stopped from the host", "已从主机停止分享")
					break loop
				case <-host.WorkspaceIdle():
					if !host.claimIdleShutdown() {
						continue tmuxReconnect
					}
					reconnectCancel()
					<-result
					reason = text("no shared terminal remains", "已经没有仍在分享的终端")
					break loop
				case <-timer.C:
					reconnectCancel()
					<-result
					exitCode = 124
					reason = text("share expired", "有效期已到")
					break loop
				case <-host.Extended():
					resetShareTimer(timer, host)
				case reconnectErr := <-result:
					reconnectCancel()
					if reconnectErr != nil {
						runErr = err
						exitCode = 1
						reason = text("relay connection failed", "中继连接异常")
						break loop
					}
					break tmuxReconnect
				}
			}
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

func (b *tmuxBridge) startSessions() {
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

func (b *tmuxBridge) attachPane(ctx context.Context, pane tmuxPane, created bool) error {
	b.mu.Lock()
	if _, exists := b.attached[pane.id]; exists {
		b.mu.Unlock()
		return nil
	}
	b.mu.Unlock()

	if !validTmuxPaneID(pane.id) {
		return localizedError("tmux pane id is invalid", "tmux 面板 ID 无效")
	}
	fifo := filepath.Join(b.tempDir, strings.TrimPrefix(pane.id, "%")+".fifo")
	if filepath.Dir(fifo) != filepath.Clean(b.tempDir) {
		return localizedError("tmux fifo path escaped the share directory", "tmux 管道路径离开了分享目录")
	}
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		return err
	}
	file, err := os.OpenFile(fifo, os.O_RDWR, 0) // #nosec G304 -- fifo name comes from a validated pane id inside the share temp dir.
	if err != nil {
		return err
	}

	var writeFn func([]byte) error
	if b.cfg.Writable {
		paneID := pane.id
		writeFn = func(data []byte) error {
			writeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return sendTmuxKeys(writeCtx, paneID, data)
		}
	}
	var terminate func() error
	if created {
		paneID := pane.id
		terminate = func() error {
			killCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, err := tmuxOutput(killCtx, "kill-pane", "-t", paneID)
			return err
		}
	}
	backend := newStreamBackend(writeFn, nil, terminate, func() error {
		return file.Close()
	})
	title := pane.title
	if strings.TrimSpace(title) == "" {
		title = pane.command
	}
	if strings.TrimSpace(title) == "" {
		title = pane.id
	}
	session, err := newExternalWorkspaceSession(title, backend, pane.cols, pane.rows, created, "tmux")
	if err != nil {
		_ = file.Close()
		return err
	}
	if err := b.host.addSession(session); err != nil {
		_ = file.Close()
		return err
	}

	attached := &tmuxAttached{pane: pane, session: session, backend: backend, fifo: fifo, file: file, created: created}
	b.mu.Lock()
	b.attached[pane.id] = attached
	b.mu.Unlock()

	go readTmuxFIFO(file, backend)
	if err := startTmuxPipe(ctx, pane.id, fifo); err != nil {
		b.dropPane(pane.id)
		return err
	}
	snapshot, err := captureTmuxPane(ctx, pane.id, b.snapshotLimit())
	if err != nil {
		b.dropPane(pane.id)
		return err
	}
	if len(snapshot) > 0 {
		session.ring.Write(snapshot)
	}
	return nil
}

func (b *tmuxBridge) syncPaneSize(pane tmuxPaneRecord) {
	b.mu.Lock()
	attached := b.attached[pane.id]
	b.mu.Unlock()
	if attached == nil || attached.session == nil {
		return
	}
	if err := b.host.resizeSession(attached.session.id, pane.cols, pane.rows); err != nil {
		return
	}
	b.mu.Lock()
	if current := b.attached[pane.id]; current != nil {
		current.pane.cols = pane.cols
		current.pane.rows = pane.rows
	}
	b.mu.Unlock()
}

func (b *tmuxBridge) createRemoteSession(cols, _ int) {
	b.mu.Lock()
	if len(b.attached)+b.creating >= maxWorkspaceSessions {
		b.mu.Unlock()
		b.host.sendSessionError(text(
			fmt.Sprintf("This workspace already has the maximum of %d terminals.", maxWorkspaceSessions),
			fmt.Sprintf("终端数量已达上限（最多 %d 个）。", maxWorkspaceSessions)))
		return
	}
	b.creating++
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.creating--
		b.mu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	paneID, err := tmuxOutput(ctx, tmuxCreateSplitArgs(b.selfPane, cols, b.helperPaneCols(ctx))...)
	if err != nil {
		b.host.sendSessionError(text(
			fmt.Sprintf("Could not create a tmux pane: %v", err),
			fmt.Sprintf("tmux 新建面板失败：%v", err)))
		return
	}
	paneID = strings.TrimSpace(paneID)
	panes, err := listTmuxPanes(ctx, b.window)
	if err != nil {
		b.host.sendSessionError(err.Error())
		return
	}
	var created tmuxPane
	for _, pane := range panes {
		if pane.id == paneID {
			created = pane.tmuxPane
			break
		}
	}
	if created.id == "" {
		b.host.sendSessionError(text("The new tmux pane disappeared.", "新建的 tmux 面板不见了。"))
		return
	}
	if err := b.attachPane(ctx, created, true); err != nil {
		_, _ = tmuxOutput(ctx, "kill-pane", "-t", created.id)
		b.host.sendSessionError(err.Error())
		return
	}
	b.mu.Lock()
	attached := b.attached[created.id]
	b.mu.Unlock()
	if attached != nil {
		go b.host.serveSession(attached.session, nil)
		b.announce(attached.session)
	}
}

func (b *tmuxBridge) helperPaneCols(ctx context.Context) int {
	panes, err := listTmuxPanes(ctx, b.window)
	if err != nil {
		return 0
	}
	for _, pane := range panes {
		if pane.id == b.selfPane {
			return pane.cols
		}
	}
	return 0
}

// tmuxCreateSplitArgs splits the helper pane. A narrower viewer gets a
// side-by-side pane at that width, so the other shared panes keep their size.
func tmuxCreateSplitArgs(selfPane string, cols, helperCols int) []string {
	args := []string{"split-window", "-P", "-F", "#{pane_id}", "-t", selfPane}
	if cols >= 20 && cols <= 320 && helperCols > cols+1 {
		args = append(args, "-h", "-l", strconv.Itoa(cols))
	}
	return args
}

func (b *tmuxBridge) watchPanes(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			panes, err := listTmuxPanes(ctx, b.window)
			if err != nil {
				continue
			}
			alive := make(map[string]tmuxPaneRecord, len(panes))
			for _, pane := range panes {
				alive[pane.id] = pane
			}
			b.mu.Lock()
			gone := make([]string, 0)
			changed := make([]tmuxPaneRecord, 0)
			for paneID, attached := range b.attached {
				pane, ok := alive[paneID]
				if !ok {
					gone = append(gone, paneID)
					continue
				}
				if attached.pane.cols != pane.cols || attached.pane.rows != pane.rows {
					changed = append(changed, pane)
				}
			}
			b.mu.Unlock()
			for _, paneID := range gone {
				b.dropPane(paneID)
			}
			for _, pane := range changed {
				b.syncPaneSize(pane)
			}
		}
	}
}

func (b *tmuxBridge) dropPane(paneID string) {
	b.mu.Lock()
	attached := b.attached[paneID]
	delete(b.attached, paneID)
	b.mu.Unlock()
	if attached == nil {
		return
	}
	stopCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	_, _ = tmuxOutput(stopCtx, "pipe-pane", "-t", paneID)
	cancel()
	attached.backend.Finish(0)
	_ = attached.file.Close()
	b.host.finishSession(attached.session, 0)
}

func (b *tmuxBridge) closeAll() {
	b.mu.Lock()
	ids := make([]string, 0, len(b.attached))
	for paneID := range b.attached {
		ids = append(ids, paneID)
	}
	b.mu.Unlock()
	for _, paneID := range ids {
		b.mu.Lock()
		attached := b.attached[paneID]
		delete(b.attached, paneID)
		b.mu.Unlock()
		if attached == nil {
			continue
		}
		stopCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, _ = tmuxOutput(stopCtx, "pipe-pane", "-t", paneID)
		cancel()
		attached.backend.Finish(0)
		_ = attached.file.Close()
	}
}

func (b *tmuxBridge) announce(session *workspaceSession) {
	b.host.streamMu.Lock()
	defer b.host.streamMu.Unlock()
	if b.host.viewers.Load() <= 0 || b.host.closed.Load() {
		return
	}
	_ = b.host.sendOutputJSONLocked(protocol.SessionEvent{
		T:       "session",
		Event:   "add",
		Session: sessionInfoPointer(session),
	})
	_ = b.host.sendOutputJSONLocked(b.host.metaLocked(session))
}

func (b *tmuxBridge) sessionTitles() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	titles := make([]string, 0, len(b.attached))
	for _, attached := range b.attached {
		titles = append(titles, attached.session.title)
	}
	return titles
}

func (b *tmuxBridge) snapshotLimit() int64 {
	if b.opts.SnapshotSize > 0 {
		return b.opts.SnapshotSize
	}
	return defaultTmuxSnapshotBytes
}

func readTmuxFIFO(file *os.File, backend *streamBackend) {
	buffer := make([]byte, 32*1024)
	for {
		n, err := file.Read(buffer)
		if n > 0 {
			_ = backend.Push(append([]byte(nil), buffer[:n]...))
		}
		if err != nil {
			return
		}
	}
}

type tmuxPaneRecord struct {
	tmuxPane
	window string
}

func listTmuxPanes(ctx context.Context, window string) ([]tmuxPaneRecord, error) {
	args := []string{"list-panes", "-F", "#{pane_id}\t#{window_id}\t#{pane_width}\t#{pane_height}\t#{pane_pipe}\t#{pane_current_command}\t#{pane_title}"}
	if window == "" {
		args = append([]string{"list-panes", "-a"}, args[1:]...)
	} else {
		args = append(args, "-t", window)
	}
	output, err := tmuxOutput(ctx, args...)
	if err != nil {
		return nil, localizedErrorf("could not list tmux panes: %w", "列出 tmux 面板失败: %w", err)
	}
	return parseTmuxPanes(output)
}

func parseTmuxPanes(output string) ([]tmuxPaneRecord, error) {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	panes := make([]tmuxPaneRecord, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.SplitN(line, "\t", 7)
		if len(fields) < 7 || !validTmuxPaneID(fields[0]) {
			return nil, localizedError("tmux returned an unexpected pane list", "tmux 返回了无法识别的面板列表")
		}
		cols, _ := strconv.Atoi(fields[2])
		rows, _ := strconv.Atoi(fields[3])
		if cols <= 0 {
			cols = 80
		}
		if rows <= 0 {
			rows = 24
		}
		panes = append(panes, tmuxPaneRecord{
			tmuxPane: tmuxPane{
				id:      fields[0],
				cols:    cols,
				rows:    rows,
				piped:   fields[4] == "1",
				command: fields[5],
				title:   fields[6],
			},
			window: fields[1],
		})
	}
	return panes, nil
}

func captureTmuxPane(ctx context.Context, paneID string, limit int64) ([]byte, error) {
	output, err := tmuxOutput(ctx, "capture-pane", "-p", "-e", "-t", paneID)
	if err != nil {
		return nil, localizedErrorf("could not read tmux pane %s: %w", "读取 tmux 面板 %s 失败: %w", paneID, err)
	}
	normalized := strings.ReplaceAll(strings.TrimRight(output, "\n"), "\n", "\r\n")
	data := []byte("\x1b[2J\x1b[H" + normalized)
	cursor, err := tmuxOutput(ctx, "display-message", "-p", "-t", paneID, "#{cursor_x} #{cursor_y}")
	if err != nil {
		return nil, localizedErrorf("could not read tmux pane %s cursor: %w", "读取 tmux 面板 %s 光标失败: %w", paneID, err)
	}
	var col, row int
	if _, scanErr := fmt.Sscanf(strings.TrimSpace(cursor), "%d %d", &col, &row); scanErr == nil {
		data = append(data, []byte(fmt.Sprintf("\x1b[%d;%dH", row+1, col+1))...)
	}
	if limit > 0 && int64(len(data)) > limit {
		data = data[int64(len(data))-limit:]
	}
	return data, nil
}

func startTmuxPipe(ctx context.Context, paneID, fifo string) error {
	command := "cat > " + shellQuote(fifo)
	_, err := tmuxOutput(ctx, "pipe-pane", "-t", paneID, command)
	if err != nil {
		return localizedErrorf("could not follow tmux pane %s: %w", "跟踪 tmux 面板 %s 失败: %w", paneID, err)
	}
	return nil
}

func sendTmuxKeys(ctx context.Context, paneID string, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	const chunkSize = 256
	for start := 0; start < len(data); start += chunkSize {
		end := start + chunkSize
		if end > len(data) {
			end = len(data)
		}
		args := make([]string, 0, 4+end-start)
		args = append(args, "send-keys", "-t", paneID, "-H")
		for _, value := range data[start:end] {
			args = append(args, fmt.Sprintf("%02x", value))
		}
		if _, err := tmuxOutput(ctx, args...); err != nil {
			return err
		}
	}
	return nil
}

func tmuxOutput(ctx context.Context, args ...string) (string, error) {
	command := exec.CommandContext(ctx, "tmux", args...) // #nosec G204 -- executable is the fixed tmux binary; callers pass pane ids and key bytes.
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			return "", err
		}
		return "", fmt.Errorf("%s", message)
	}
	return string(output), nil
}

func validTmuxPaneID(value string) bool {
	if len(value) < 2 || value[0] != '%' {
		return false
	}
	for _, char := range value[1:] {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}
