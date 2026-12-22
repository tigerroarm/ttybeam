package share

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
	"github.com/tigerroarm/ttybeam/internal/crypto"
	"github.com/tigerroarm/ttybeam/internal/protocol"
	"github.com/tigerroarm/ttybeam/internal/pty"
)

const (
	outboundQueueCapacity = 1024
	outboundEnqueueWait   = 10 * time.Second
	outboundFlushWait     = 2 * time.Second
	// Match the relay host grace window so a resume can still land.
	hostResumeWindow = 60 * time.Second
)

type localizedSentinel struct {
	english string
	chinese string
}

func (e localizedSentinel) Error() string {
	return text(e.english, e.chinese)
}

var errOutboundBackpressure = localizedSentinel{
	english: "relay outbound queue is full; the local PTY has been protected",
	chinese: "中继发送队列积压，已保护本地 PTY",
}

type outboundMessage struct {
	messageType int
	payload     []byte
}

type hostSession struct {
	ws           *websocket.Conn
	codec        *wire.Codec
	material     protocol.Material
	resumeSecret string
	resumeOnly   bool
	endpoint     string
	cfg          Config
	started      time.Time
	expiresAt    time.Time
	extended     chan struct{}

	viewers   atomic.Int32
	closed    atomic.Bool
	viewerSeq *protocol.ViewerSequenceTracker

	streamMu      sync.Mutex
	writeMu       sync.Mutex
	inputMu       sync.Mutex
	closeMu       sync.Once
	writerMu      sync.Once
	callbackMu    sync.RWMutex
	sessions      map[string]*workspaceSession
	order         []string
	initialID     string
	creating      int
	ending        bool // workspace lifecycle, protected by streamMu; not a transport disconnect
	sessionSeq    int
	initialEnd    chan int
	workspaceIdle chan struct{}
	initialGone   atomic.Bool

	outbound    chan outboundMessage
	writerStop  chan struct{}
	writerDone  chan struct{}
	readerDone  chan struct{}
	enqueueWait time.Duration

	errCh     chan error
	outputSeq uint64

	onViewers  func(int)
	createSess func(cols, rows int)

	localOut   io.Writer
	localFocus string
}

func newHostSession(cfg Config, material protocol.Material, codec *wire.Codec) *hostSession {
	return &hostSession{
		codec:         codec,
		material:      material,
		cfg:           cfg,
		started:       time.Now(),
		expiresAt:     time.Now().Add(cfg.TTL),
		extended:      make(chan struct{}, 1),
		errCh:         make(chan error, 1),
		initialEnd:    make(chan int, 1),
		workspaceIdle: make(chan struct{}, 1),
		viewerSeq:     protocol.NewViewerSequenceTracker(),
		sessions:      make(map[string]*workspaceSession),
		outbound:      make(chan outboundMessage, outboundQueueCapacity),
		writerStop:    make(chan struct{}),
		enqueueWait:   outboundEnqueueWait,
	}
}

func (h *hostSession) connectAny(ctx context.Context, endpoints []string) (string, error) {
	if len(endpoints) == 0 {
		return "", localizedError("relay URL is missing", "缺少中继地址")
	}
	var last error
	for index, endpoint := range endpoints {
		err := h.connect(ctx, endpoint)
		if err == nil {
			h.endpoint = endpoint
			return endpoint, nil
		}
		last = err
		h.resetAfterFailedConnect()
		if index+1 == len(endpoints) {
			break
		}
	}
	return "", last
}

func (h *hostSession) reconnect(ctx context.Context, _ []string) error {
	if err := h.dropConnection(ctx); err != nil {
		return err
	}
	h.resumeOnly = true
	defer func() { h.resumeOnly = false }()
	for {
		select {
		case <-h.errCh:
		default:
			h.resetAfterFailedConnect()
			h.viewerSeq = protocol.NewViewerSequenceTracker()
			h.viewers.Store(0)
			return h.dialUntil(ctx, h.resumeEndpoints())
		}
	}
}

func (h *hostSession) resumeEndpoints() []string {
	if h.endpoint == "" {
		return nil
	}
	return []string{h.endpoint}
}

func (h *hostSession) dropConnection(ctx context.Context) error {
	h.closed.Store(true)
	if h.ws != nil {
		_ = h.ws.Close()
	}
	select {
	case <-h.writerStop:
	default:
		close(h.writerStop)
	}
	if err := h.waitForConnectionLoops(ctx); err != nil {
		return err
	}
	h.ws = nil
	return nil
}

func (h *hostSession) dialUntil(ctx context.Context, endpoints []string) error {
	deadline := time.Now().Add(hostResumeWindow)
	var last error
	for {
		if _, err := h.connectAny(ctx, endpoints); err == nil {
			for {
				select {
				case <-h.errCh:
				default:
					h.startWriter()
					h.startReader()
					return nil
				}
			}
		} else {
			last = err
		}
		if !time.Now().Before(deadline) {
			return last
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
		h.resetAfterFailedConnect()
	}
}

func (h *hostSession) waitForConnectionLoops(ctx context.Context) error {
	deadline := time.NewTimer(12 * time.Second)
	defer deadline.Stop()
	for _, done := range []chan struct{}{h.readerDone, h.writerDone} {
		if done == nil {
			continue
		}
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return localizedError("timed out waiting for the previous relay connection to stop", "等待上一条中继连接结束超时")
		}
	}
	return nil
}

func (h *hostSession) startReader() {
	conn := h.ws
	done := make(chan struct{})
	h.readerDone = done
	go func() {
		defer close(done)
		h.readLoop(conn)
	}()
}

func (h *hostSession) resetAfterFailedConnect() {
	if h.ws != nil {
		_ = h.ws.Close()
		h.ws = nil
	}
	h.closed.Store(false)
	h.closeMu = sync.Once{}
	h.writerStop = make(chan struct{})
	h.writerMu = sync.Once{}
}

func (h *hostSession) connect(ctx context.Context, endpoint string) error {
	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
		Proxy:            websocket.DefaultDialer.Proxy,
	}
	conn, resp, err := dialer.DialContext(ctx, endpoint, nil)
	if resp != nil && resp.Body != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		if resp != nil {
			return localizedErrorf("could not connect to the relay (HTTP %s): %w", "连接中继失败（HTTP %s）: %w", resp.Status, err)
		}
		return localizedErrorf("could not connect to the relay: %w", "连接中继失败: %w", err)
	}
	h.ws = conn
	h.ws.SetReadLimit(1 << 20)
	stopHandshake := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopHandshake()

	if err := h.ensureResumeSecret(); err != nil {
		h.abortConnect()
		return err
	}
	ttl := h.ttlSecondsLocked()
	if ttl < 1 {
		h.abortConnect()
		return localizedError("share expired", "有效期已到")
	}
	hello := protocol.Hello{
		V:          protocol.Version,
		T:          "hello",
		Role:       "host",
		Auth:       protocol.Auth(h.material.OutSecret),
		TTL:        ttl,
		Name:       h.cfg.Name,
		Resume:     protocol.Auth(h.resumeSecret),
		ResumeOnly: h.resumeOnly,
	}
	if err := h.writeJSONDirect(hello); err != nil {
		h.abortConnect()
		return localizedErrorf("could not send relay hello: %w", "发送中继问候消息失败: %w", err)
	}

	if err := h.ws.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		h.abortConnect()
		return localizedErrorf("could not set the relay handshake deadline: %w", "设置中继握手期限失败: %w", err)
	}
	messageType, payload, err := h.ws.ReadMessage()
	if err != nil {
		h.abortConnect()
		return localizedErrorf("timed out waiting for relay ready: %w", "等待中继就绪消息失败: %w", err)
	}
	if messageType != websocket.TextMessage {
		h.abortConnect()
		return localizedError("relay ready must be a text JSON message", "中继就绪消息必须是文本 JSON")
	}
	var ready protocol.Ready
	if err := json.Unmarshal(payload, &ready); err != nil {
		h.abortConnect()
		return localizedErrorf("could not parse relay ready: %w", "解析中继就绪消息失败: %w", err)
	}
	if ready.V != protocol.Version || ready.T != "ready" || ready.Role != "host" {
		h.abortConnect()
		return localizedError("the relay did not confirm the host room", "中继没有确认主机房间")
	}
	if ready.Room != "" && ready.Room != h.material.RoomID {
		h.abortConnect()
		return localizedError("relay ready returned the wrong room", "中继就绪消息返回了错误的房间")
	}
	if err := h.ws.SetReadDeadline(time.Time{}); err != nil {
		h.abortConnect()
		return localizedErrorf("could not clear the relay read deadline: %w", "清除中继读取期限失败: %w", err)
	}
	return nil
}

func (h *hostSession) ensureResumeSecret() error {
	if h.resumeSecret != "" {
		return nil
	}
	secret, err := protocol.GenerateResumeSecret()
	if err != nil {
		return err
	}
	h.resumeSecret = secret
	return nil
}

func (h *hostSession) abortConnect() {
	if h.ws != nil {
		_ = h.ws.Close()
		h.ws = nil
	}
}

func (h *hostSession) startWriter() {
	h.writerMu.Do(func() {
		conn := h.ws
		stop := h.writerStop
		done := make(chan struct{})
		h.writerDone = done
		go func() {
			defer close(done)
			for {
				select {
				case <-stop:
					h.drainOutbound()
					return
				case message := <-h.outbound:
					if err := h.writeMessageOn(conn, message.messageType, message.payload); err != nil {
						if !h.closed.Load() {
							h.report(localizedErrorf("could not send a relay message: %w", "发送中继消息失败: %w", err))
						}
						return
					}
				}
			}
		}()
	})
}

func (h *hostSession) addInitialSession(session *workspaceSession) error {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()
	if h.initialID != "" {
		return errors.New("initial session already exists")
	}
	session.initial = true
	h.sessions[session.id] = session
	h.order = append(h.order, session.id)
	h.initialID = session.id
	return nil
}

func (h *hostSession) addSession(session *workspaceSession) error {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()
	if h.ending || h.closed.Load() {
		return net.ErrClosed
	}
	if len(h.sessions) >= maxWorkspaceSessions {
		return localizedErrorf("a workspace can contain at most %d terminals", "工作区最多包含 %d 个终端", maxWorkspaceSessions)
	}
	if _, exists := h.sessions[session.id]; exists {
		return errors.New("session already exists")
	}
	h.sessions[session.id] = session
	h.order = append(h.order, session.id)
	return nil
}

func (h *hostSession) initialSessionID() string {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()
	return h.initialID
}

func (h *hostSession) InitialEnded() <-chan int {
	return h.initialEnd
}

func (h *hostSession) WorkspaceIdle() <-chan struct{} {
	return h.workspaceIdle
}

func (h *hostSession) focusFirstLiveSession() {
	h.streamMu.Lock()
	next := ""
	for _, sid := range h.order {
		if session := h.sessions[sid]; session != nil && !session.closed {
			next = sid
			break
		}
	}
	h.streamMu.Unlock()
	if next != "" {
		h.focusLocalSession(next)
	}
}

func (h *hostSession) HasLiveSessions() bool {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()
	return len(h.sessions) > 0 || h.creating > 0
}

func (h *hostSession) noteInitialGone() {
	h.initialGone.Store(true)
	h.noteWorkspaceIdle()
}

// claimIdleShutdown ends the share only when the first shell is gone and no
// terminal is alive or still being created. The check and the close flag share
// streamMu with session creation. Do not mark the transport closed here:
// it may be reconnecting, and the final workspace-ended event still needs
// a live writer if there is one.
func (h *hostSession) claimIdleShutdown() bool {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()
	if !h.initialGone.Load() || len(h.sessions) > 0 || h.creating > 0 || h.ending {
		return false
	}
	h.ending = true
	return true
}

func (h *hostSession) noteWorkspaceIdle() {
	if !h.initialGone.Load() || h.HasLiveSessions() {
		return
	}
	select {
	case h.workspaceIdle <- struct{}{}:
	default:
	}
}

func (h *hostSession) Errors() <-chan error {
	return h.errCh
}

func (h *hostSession) setViewerCallback(callback func(int)) {
	h.callbackMu.Lock()
	defer h.callbackMu.Unlock()
	h.onViewers = callback
}

func (h *hostSession) setCreateSessionCallback(callback func(cols, rows int)) {
	h.callbackMu.Lock()
	defer h.callbackMu.Unlock()
	h.createSess = callback
}

func (h *hostSession) readLoop(conn *websocket.Conn) {
	if conn == nil {
		return
	}
	for {
		messageType, payload, err := conn.ReadMessage()
		if err != nil {
			if !h.closed.Load() && h.ws == conn {
				h.report(localizedErrorf("relay connection closed: %w", "中继连接已断开: %w", err))
			}
			return
		}

		switch messageType {
		case websocket.TextMessage:
			h.handleControl(payload)
		case websocket.BinaryMessage:
			h.handleViewerFrame(payload)
		}
	}
}

func (h *hostSession) handleControl(payload []byte) {
	var message struct {
		T        string `json:"t"`
		Event    string `json:"event"`
		Name     string `json:"name"`
		ViewerID string `json:"viewer_id"`
		Code     string `json:"code"`
		Message  string `json:"message"`
		TTL      int    `json:"ttl"`
	}
	if err := json.Unmarshal(payload, &message); err != nil {
		return
	}

	switch message.T {
	case "ready":
		return
	case "peer":
		switch message.Event {
		case "join":
			h.handleViewerJoin(message.ViewerID, message.Name)
		case "leave":
			h.handleViewerLeave(message.ViewerID)
		}
	case "extended":
		h.applyExtendedTTL(message.TTL)
	case "error":
		h.report(localizedErrorf("relay rejected the session %s: %s", "中继拒绝会话 %s: %s", message.Code, message.Message))
	}
}

func (h *hostSession) handleViewerJoin(viewerID, _ string) {
	if !h.viewerSeq.Join(viewerID) {
		return
	}
	h.streamMu.Lock()
	viewers := h.viewers.Add(1)
	err := h.sendWorkspaceLocked(viewerID)
	h.streamMu.Unlock()

	h.notifyViewers(viewers)
	if err != nil && !errors.Is(err, errOutboundBackpressure) && !errors.Is(err, net.ErrClosed) {
		h.report(localizedErrorf("could not send the workspace snapshot to the new viewer: %w", "向新 viewer 发送工作区快照失败: %w", err))
	}
}

func (h *hostSession) handleViewerLeave(viewerID string) {
	if !h.viewerSeq.Leave(viewerID) {
		return
	}
	var viewers int32
	for {
		current := h.viewers.Load()
		if current <= 0 {
			break
		}
		if h.viewers.CompareAndSwap(current, current-1) {
			viewers = current - 1
			break
		}
	}
	h.notifyViewers(viewers)
}

func (h *hostSession) notifyViewers(viewers int32) {
	h.callbackMu.RLock()
	callback := h.onViewers
	h.callbackMu.RUnlock()
	if callback != nil {
		callback(int(viewers))
	}
}

func (h *hostSession) setLocalOutput(out io.Writer) {
	h.streamMu.Lock()
	h.localOut = out
	if h.localFocus == "" {
		h.localFocus = h.initialID
	}
	h.streamMu.Unlock()
}

func (h *hostSession) locallyFocused(sessionID string) bool {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()
	if h.localOut == nil {
		return false
	}
	focus := h.localFocus
	if focus == "" {
		focus = h.initialID
	}
	return focus == sessionID
}

func (h *hostSession) writeLocalInput(data []byte) {
	h.streamMu.Lock()
	focus := h.localFocus
	if focus == "" {
		focus = h.initialID
	}
	session := h.sessions[focus]
	h.streamMu.Unlock()
	if session == nil || session.closed || session.backend == nil || len(data) == 0 {
		return
	}
	h.inputMu.Lock()
	_, _ = session.backend.Write(data)
	h.inputMu.Unlock()
}

func (h *hostSession) cycleLocalFocus() {
	h.streamMu.Lock()
	if len(h.order) == 0 {
		h.streamMu.Unlock()
		return
	}
	current := h.localFocus
	if current == "" {
		current = h.initialID
	}
	next := h.order[0]
	for index, sid := range h.order {
		if sid == current {
			next = h.order[(index+1)%len(h.order)]
			break
		}
	}
	h.streamMu.Unlock()
	h.focusLocalSession(next)
}

func (h *hostSession) focusLocalSession(sessionID string) {
	h.streamMu.Lock()
	session := h.sessions[sessionID]
	out := h.localOut
	if session == nil || session.closed || out == nil {
		h.streamMu.Unlock()
		return
	}
	h.localFocus = sessionID
	snapshot := session.ring.Snapshot()
	title := session.title
	// Reset modes left by the previous session, then replay this one while
	// output publication is still excluded.
	_, _ = out.Write([]byte("\x1bc"))
	if len(snapshot) > 0 {
		_, _ = out.Write(snapshot)
	}
	_, _ = fmt.Fprintf(out, "\r\n[%s]\r\n", title)
	h.streamMu.Unlock()
}

func (h *hostSession) serveSession(session *workspaceSession, localOut io.Writer) {
	if localOut != nil {
		h.setLocalOutput(localOut)
	}
	if session.backend == nil {
		return
	}
	buffer := make([]byte, 32*1024)
	for {
		n, err := session.backend.Read(buffer)
		if n > 0 {
			chunk := append([]byte(nil), buffer[:n]...)
			if publishErr := h.publishSession(session.id, chunk); publishErr != nil && !errors.Is(publishErr, errOutboundBackpressure) {
				h.report(publishErr)
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, syscall.EIO) {
				h.report(localizedErrorf("could not read PTY %s: %w", "读取 PTY %s 失败: %w", session.id, err))
			}
			break
		}
	}

	code := session.backend.Wait()
	focused := h.locallyFocused(session.id)
	h.finishSession(session, code)
	if focused && !session.initial {
		h.focusLocalSession(h.initialSessionID())
	}
	if session.initial {
		select {
		case h.initialEnd <- code:
		default:
		}
		if h.HasLiveSessions() {
			h.focusFirstLiveSession()
		}
	}
	h.noteWorkspaceIdle()
}

func (h *hostSession) publishSession(sid string, chunk []byte) error {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()

	session := h.sessions[sid]
	if session == nil || session.closed {
		return nil
	}
	session.ring.Write(chunk)
	h.writeLocalLocked(sid, chunk)
	if h.viewers.Load() <= 0 || h.closed.Load() {
		return nil
	}
	return h.sendOutputJSONLocked(protocol.NewTerm(sid, chunk))
}

func (h *hostSession) writeLocalLocked(sessionID string, chunk []byte) {
	if h.localOut == nil || len(chunk) == 0 {
		return
	}
	focus := h.localFocus
	if focus == "" {
		focus = h.initialID
	}
	if focus != sessionID {
		return
	}
	if _, err := h.localOut.Write(chunk); err != nil {
		h.report(localizedErrorf("could not write to the local terminal: %w", "写入本地终端失败: %w", err))
	}
}

func (h *hostSession) resizeSession(sid string, cols, rows int) error {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()

	session := h.sessions[sid]
	if session == nil || session.closed {
		return fmt.Errorf("session not found")
	}
	if session.backend == nil {
		return fmt.Errorf("session backend not available")
	}
	if err := session.backend.Resize(cols, rows); err != nil {
		return err
	}
	session.cols = cols
	session.rows = rows
	if h.viewers.Load() <= 0 || h.closed.Load() {
		return nil
	}
	return h.sendOutputJSONLocked(h.metaLocked(session))
}

func (h *hostSession) resizeLocalSessions(cols, rows int) error {
	h.streamMu.Lock()
	ids := append([]string(nil), h.order...)
	h.streamMu.Unlock()
	if len(ids) == 0 {
		return fmt.Errorf("initial session not found")
	}
	var first error
	for _, sid := range ids {
		h.streamMu.Lock()
		session := h.sessions[sid]
		initial := session != nil && session.initial
		h.streamMu.Unlock()
		if !initial {
			continue
		}
		if err := h.resizeSession(sid, cols, rows); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (h *hostSession) createRemoteSession(cols, rows int) {
	h.streamMu.Lock()
	if h.ending || h.closed.Load() {
		h.streamMu.Unlock()
		return
	}
	if len(h.sessions)+h.creating >= maxWorkspaceSessions {
		h.streamMu.Unlock()
		h.sendSessionError(text(
			fmt.Sprintf("This workspace already has the maximum of %d terminals.", maxWorkspaceSessions),
			fmt.Sprintf("会话数量已达上限（最多 %d 个）。", maxWorkspaceSessions)))
		return
	}
	h.creating++
	h.sessionSeq++
	number := h.sessionSeq + 1
	title := fmt.Sprintf(text("Terminal %d", "终端 %d"), number)
	h.streamMu.Unlock()

	command := h.cfg.commandForNewSession()
	terminal, err := pty.Open(command, os.Environ(), pty.SizeFromInts(cols, rows))
	if err != nil {
		h.streamMu.Lock()
		h.creating--
		h.streamMu.Unlock()
		h.sendSessionError(text(
			fmt.Sprintf("Could not create a terminal: %v", err),
			fmt.Sprintf("创建终端失败：%v", err)))
		h.noteWorkspaceIdle()
		return
	}

	session, err := newWorkspaceSession(title, terminal, cols, rows, false)
	if err != nil {
		_ = terminal.Kill()
		_ = terminal.Close()
		h.streamMu.Lock()
		h.creating--
		h.streamMu.Unlock()
		h.sendSessionError(err.Error())
		h.noteWorkspaceIdle()
		return
	}

	h.streamMu.Lock()
	h.creating--
	if h.ending || h.closed.Load() {
		h.streamMu.Unlock()
		_ = terminal.Kill()
		_ = terminal.Close()
		h.noteWorkspaceIdle()
		return
	}
	h.sessions[session.id] = session
	h.order = append(h.order, session.id)
	if h.viewers.Load() > 0 {
		if err := h.sendOutputJSONLocked(protocol.SessionEvent{
			T:       "session",
			Event:   "add",
			Session: sessionInfoPointer(session),
		}); err != nil {
			h.report(localizedErrorf("could not announce the new terminal: %w", "广播新终端失败: %w", err))
		}
		if err := h.sendOutputJSONLocked(h.metaLocked(session)); err != nil {
			h.report(localizedErrorf("could not announce the new terminal metadata: %w", "广播新终端信息失败: %w", err))
		}
	}
	h.streamMu.Unlock()

	go h.serveSession(session, nil)
}

func sessionInfoPointer(session *workspaceSession) *protocol.SessionInfo {
	info := session.info()
	return &info
}

func (h *hostSession) closeRemoteSession(sid string) {
	h.streamMu.Lock()
	session := h.sessions[sid]
	if session == nil || session.closed {
		h.streamMu.Unlock()
		return
	}
	if session.initial {
		h.streamMu.Unlock()
		h.sendSessionError(text(
			"The initial terminal cannot be closed remotely. Ending the share closes the whole workspace.",
			"主终端不能从远程单独关闭；结束分享会关闭整个工作区。"))
		return
	}
	if !session.closable {
		h.streamMu.Unlock()
		h.sendSessionError(text(
			"This terminal belongs to an existing pane and cannot be closed remotely.",
			"这个终端来自已有面板，不能从远程单独关闭。"))
		return
	}
	h.streamMu.Unlock()
	if session.backend != nil {
		_ = session.backend.Terminate()
	}
}

func (h *hostSession) finishSession(session *workspaceSession, code int) {
	h.streamMu.Lock()
	if session.closed {
		h.streamMu.Unlock()
		return
	}
	session.closed = true
	delete(h.sessions, session.id)
	for index, sid := range h.order {
		if sid == session.id {
			h.order = append(h.order[:index], h.order[index+1:]...)
			break
		}
	}
	if h.viewers.Load() > 0 && !h.closed.Load() {
		if err := h.sendOutputJSONLocked(protocol.NewExit(session.id, code)); err != nil {
			h.report(localizedErrorf("could not send the terminal exit status: %w", "发送终端退出状态失败: %w", err))
		}
		if err := h.sendOutputJSONLocked(protocol.SessionEvent{
			T:       "session",
			Event:   "remove",
			Session: sessionInfoPointer(session),
		}); err != nil {
			h.report(localizedErrorf("could not announce the closed terminal: %w", "广播终端关闭失败: %w", err))
		}
	}
	h.streamMu.Unlock()

	if session.backend != nil {
		h.inputMu.Lock()
		_ = session.backend.Close()
		h.inputMu.Unlock()
	}
}

func (h *hostSession) sendSessionError(message string) {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()
	if h.closed.Load() || h.viewers.Load() <= 0 {
		return
	}
	if err := h.sendOutputJSONLocked(protocol.SessionEvent{
		T:       "session",
		Event:   "error",
		Message: message,
	}); err != nil {
		h.report(localizedErrorf("could not send the workspace error: %w", "发送工作区错误失败: %w", err))
	}
}

func (h *hostSession) sendWorkspaceEnd(reason string) {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()
	if h.closed.Load() || h.viewers.Load() <= 0 {
		return
	}
	if err := h.sendOutputJSONLocked(protocol.SessionEvent{
		T:       "session",
		Event:   "ended",
		Message: reason,
	}); err != nil {
		h.report(localizedErrorf("could not send the workspace ended state: %w", "发送工作区结束状态失败: %w", err))
	}
}

func (h *hostSession) finish(reason string) {
	h.streamMu.Lock()
	h.ending = true
	h.streamMu.Unlock()
	if h.ws == nil {
		h.closeDisconnectedRoom()
	}
	h.sendWorkspaceEnd(reason)
	h.flushOutbound(outboundFlushWait)
	h.close()
}

func (h *hostSession) closeDisconnectedRoom() {
	if h.endpoint == "" || h.resumeSecret == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	h.resumeOnly = true
	h.closed.Store(false)
	err := h.connect(ctx, h.endpoint)
	h.resumeOnly = false
	if err != nil {
		return
	}
	if h.ws != nil {
		deadline := time.Now().Add(time.Second)
		_ = h.ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), deadline)
		_ = h.ws.Close()
		h.ws = nil
	}
	h.closed.Store(true)
}

func (h *hostSession) sendWorkspaceLocked(viewerID string) error {
	if h.closed.Load() {
		return net.ErrClosed
	}
	workspace := protocol.Workspace{
		T:        "workspace",
		Name:     h.cfg.Name,
		Writable: h.cfg.Writable,
		TTL:      h.ttlSecondsLocked(),
		Sessions: make([]protocol.SessionInfo, 0, len(h.order)),
	}
	replay := make([]*workspaceSession, 0, len(h.order))
	for _, sid := range h.order {
		if session := h.sessions[sid]; session != nil && !session.closed {
			workspace.Sessions = append(workspace.Sessions, session.info())
			replay = append(replay, session)
		}
	}
	if err := h.sendDirectedOutputJSONLocked(viewerID, workspace); err != nil {
		return err
	}
	for _, session := range prioritizeShortReplays(replay) {
		if err := h.sendDirectedOutputJSONLocked(viewerID, h.metaLocked(session)); err != nil {
			return err
		}
		for _, snapshot := range protocol.SnapshotChunks(session.id, session.ring.Snapshot()) {
			if err := h.sendDirectedOutputJSONLocked(viewerID, snapshot); err != nil {
				return err
			}
		}
	}
	return nil
}

// prioritizeShortReplays lets small terminals become usable before an earlier
// long history fills the link. It never changes the workspace tab order or
// the order of bytes within a terminal. Limit the bytes moved in front of a
// large terminal so the preferred large terminal cannot be starved.
func prioritizeShortReplays(sessions []*workspaceSession) []*workspaceSession {
	firstBulk := -1
	for i, session := range sessions {
		if session.ring.Len() >= 4*protocol.SnapshotChunkBytes {
			firstBulk = i
			break
		}
	}
	if firstBulk == -1 || firstBulk == len(sessions)-1 {
		return sessions
	}
	priorityBudget := protocol.SnapshotChunkBytes
	prioritized := make([]*workspaceSession, 0, len(sessions))
	prioritized = append(prioritized, sessions[:firstBulk]...)
	remaining := make([]*workspaceSession, 0, len(sessions)-firstBulk)
	for _, session := range sessions[firstBulk:] {
		cost := max(1, session.ring.Len())
		if cost > priorityBudget {
			remaining = append(remaining, session)
			continue
		}
		priorityBudget -= cost
		prioritized = append(prioritized, session)
	}
	return append(prioritized, remaining...)
}

func (h *hostSession) metaLocked(session *workspaceSession) protocol.Meta {
	return protocol.NewMeta(
		session.id,
		session.cols,
		session.rows,
		session.title,
		h.ttlSecondsLocked(),
		h.cfg.Writable,
	)
}

func (h *hostSession) ttlSecondsLocked() int {
	remaining := time.Until(h.expiresAt)
	if remaining <= 0 {
		return 0
	}
	return int((remaining + time.Second - 1) / time.Second)
}

func (h *hostSession) deadline() time.Time {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()
	return h.expiresAt
}

func (h *hostSession) Extended() <-chan struct{} {
	return h.extended
}

func (h *hostSession) RequestExtend() {
	h.streamMu.Lock()
	remaining := h.ttlSecondsLocked()
	maxRemaining := int(time.Until(h.started.Add(time.Duration(protocol.MaxTTLSeconds) * time.Second)).Seconds())
	h.streamMu.Unlock()
	if remaining < 1 || maxRemaining <= remaining {
		return
	}
	want := remaining + 30*60
	if want > maxRemaining {
		want = maxRemaining
	}
	if want > protocol.MaxTTLSeconds {
		want = protocol.MaxTTLSeconds
	}
	payload, err := json.Marshal(map[string]any{"v": protocol.Version, "t": "extend", "ttl": want})
	if err != nil {
		return
	}
	_ = h.enqueueMessage(websocket.TextMessage, payload)
}

func (h *hostSession) applyExtendedTTL(ttl int) {
	if ttl < 1 {
		return
	}
	h.streamMu.Lock()
	h.expiresAt = time.Now().Add(time.Duration(ttl) * time.Second)
	ids := append([]string(nil), h.order...)
	h.streamMu.Unlock()
	for _, sid := range ids {
		h.streamMu.Lock()
		session := h.sessions[sid]
		if session != nil && !session.closed && h.viewers.Load() > 0 && !h.closed.Load() {
			_ = h.sendOutputJSONLocked(h.metaLocked(session))
		}
		h.streamMu.Unlock()
	}
	select {
	case h.extended <- struct{}{}:
	default:
	}
}

func (h *hostSession) sendOutputJSONLocked(message any) error {
	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}
	seq := h.outputSeq
	h.outputSeq++
	frame, err := h.codec.SealOutput(seq, payload)
	if err != nil {
		return err
	}
	return h.writeBinary(frame)
}

func (h *hostSession) sendDirectedOutputJSONLocked(viewerID string, message any) error {
	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}
	seq := h.outputSeq
	h.outputSeq++
	frame, err := h.codec.SealDirectedOutput(viewerID, seq, payload)
	if err != nil {
		return err
	}
	return h.writeBinary(frame)
}

func (h *hostSession) handleViewerFrame(frame []byte) {
	if !h.cfg.Writable || !h.codec.InputEnabled() || len(frame) == 0 || frame[0] != wire.FrameInput {
		return
	}
	headerViewerID, ok := wire.InputViewerID(frame)
	if !ok || !h.viewerSeq.IsActive(headerViewerID) {
		return
	}
	viewerID, seq, plaintext, err := h.codec.OpenInput(frame)
	if err != nil {
		return
	}
	if viewerID != headerViewerID || !h.viewerSeq.Accept(viewerID, seq) {
		return
	}
	var message struct {
		T      string `json:"t"`
		Action string `json:"action"`
		SID    string `json:"sid"`
		D      string `json:"d"`
		Cols   int    `json:"cols"`
		Rows   int    `json:"rows"`
	}
	if err := json.Unmarshal(plaintext, &message); err != nil {
		return
	}

	switch message.T {
	case "input":
		raw, err := base64.StdEncoding.DecodeString(message.D)
		if err != nil || len(raw) == 0 || len(raw) > wire.MaxInputChunkBytes {
			return
		}
		h.writeSessionInput(message.SID, raw)
	case "control":
		h.handleRemoteControl(message.Action, message.SID, message.Cols, message.Rows)
	}
}

func (h *hostSession) writeSessionInput(sid string, raw []byte) {
	h.streamMu.Lock()
	session := h.sessions[sid]
	if session == nil || session.closed || session.backend == nil {
		h.streamMu.Unlock()
		return
	}
	backend := session.backend
	h.streamMu.Unlock()

	h.inputMu.Lock()
	defer h.inputMu.Unlock()
	h.streamMu.Lock()
	closed := session.closed || h.sessions[sid] != session
	h.streamMu.Unlock()
	if closed {
		return
	}
	_, _ = backend.Write(raw)
}

func (h *hostSession) handleRemoteControl(action, sid string, cols, rows int) {
	switch action {
	case "create":
		cols = clampDimension(cols, 20, 320, 100)
		rows = clampDimension(rows, 5, 160, 32)
		h.callbackMu.RLock()
		callback := h.createSess
		h.callbackMu.RUnlock()
		if callback != nil {
			h.createExternalSession(callback, cols, rows)
		} else {
			h.createRemoteSession(cols, rows)
		}
	case "close":
		h.closeRemoteSession(sid)
	default:
		h.sendSessionError(text("Unsupported terminal action.", "不支持的终端操作。"))
	}
}

// External adapters create sessions asynchronously with respect to workspace
// shutdown. Reserve creation under streamMu just like a locally created PTY.
func (h *hostSession) createExternalSession(callback func(int, int), cols, rows int) {
	h.streamMu.Lock()
	if h.ending || h.closed.Load() {
		h.streamMu.Unlock()
		return
	}
	h.creating++
	h.streamMu.Unlock()
	defer func() {
		h.streamMu.Lock()
		h.creating--
		h.streamMu.Unlock()
		h.noteWorkspaceIdle()
	}()

	callback(cols, rows)
}

func clampDimension(value, minimum, maximum, fallback int) int {
	if value < minimum || value > maximum {
		return fallback
	}
	return value
}

func (h *hostSession) writeJSONDirect(value any) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return h.writeMessageDirect(websocket.TextMessage, payload)
}

func (h *hostSession) writeBinary(payload []byte) error {
	return h.enqueueMessage(websocket.BinaryMessage, payload)
}

func (h *hostSession) enqueueMessage(messageType int, payload []byte) error {
	if h.closed.Load() {
		return net.ErrClosed
	}
	message := outboundMessage{messageType: messageType, payload: payload}
	select {
	case <-h.writerStop:
		return net.ErrClosed
	case h.outbound <- message:
		return nil
	default:
	}

	wait := h.enqueueWait
	if wait <= 0 {
		wait = outboundEnqueueWait
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-h.writerStop:
		return net.ErrClosed
	case h.outbound <- message:
		return nil
	case <-timer.C:
		return errOutboundBackpressure
	}
}

func (h *hostSession) flushOutbound(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if len(h.outbound) == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (h *hostSession) drainOutbound() {
	for {
		select {
		case message := <-h.outbound:
			_ = h.writeMessageDirect(message.messageType, message.payload)
		default:
			return
		}
	}
}

func (h *hostSession) writeMessageDirect(messageType int, payload []byte) error {
	return h.writeMessageOn(h.ws, messageType, payload)
}

func (h *hostSession) writeMessageOn(conn *websocket.Conn, messageType int, payload []byte) error {
	h.writeMu.Lock()
	defer h.writeMu.Unlock()
	if h.closed.Load() {
		return net.ErrClosed
	}
	if conn == nil || h.ws != conn {
		return net.ErrClosed
	}
	if err := conn.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	return conn.WriteMessage(messageType, payload)
}

func (h *hostSession) report(err error) {
	if err == nil {
		return
	}
	select {
	case h.errCh <- err:
	default:
	}
}

func (h *hostSession) closeSessions() {
	h.streamMu.Lock()
	sessions := make([]*workspaceSession, 0, len(h.sessions))
	for _, session := range h.sessions {
		sessions = append(sessions, session)
	}
	h.sessions = make(map[string]*workspaceSession)
	h.order = nil
	h.streamMu.Unlock()

	for _, session := range sessions {
		if session == nil || session.backend == nil {
			continue
		}
		h.inputMu.Lock()
		_ = session.backend.Terminate()
		_ = session.backend.Close()
		h.inputMu.Unlock()
	}
}

func (h *hostSession) close() {
	h.closeMu.Do(func() {
		h.streamMu.Lock()
		h.ending = true
		h.streamMu.Unlock()
		h.closeSessions()
		close(h.writerStop)
		h.closed.Store(true)
		if h.ws != nil {
			deadline := time.Now().Add(time.Second)
			_ = h.ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), deadline)
			_ = h.ws.Close()
		}
	})
}
