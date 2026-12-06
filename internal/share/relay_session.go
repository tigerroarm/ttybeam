package share

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/tigerroarm/ttybeam/internal/crypto"
	"github.com/tigerroarm/ttybeam/internal/protocol"
	"github.com/tigerroarm/ttybeam/internal/pty"
)

const outboundQueueCapacity = 256

var errOutboundBackpressure = errors.New("relay 发送队列积压，已保护本地 PTY")

type outboundMessage struct {
	messageType int
	payload     []byte
}

type hostSession struct {
	ws       *websocket.Conn
	codec    *wire.Codec
	ring     *protocol.Ring
	material protocol.Material
	cfg      Config
	started  time.Time

	viewers   atomic.Int32
	closed    atomic.Bool
	viewerSeq *protocol.ViewerSequenceTracker

	streamMu sync.Mutex
	writeMu  sync.Mutex
	inputMu  sync.Mutex
	closeMu  sync.Once
	writerMu sync.Once

	outbound   chan outboundMessage
	writerStop chan struct{}

	cols      int
	rows      int
	title     string
	pty       *pty.Session
	errCh     chan error
	outputSeq uint64

	onViewers func(int)
}

func newHostSession(cfg Config, material protocol.Material, codec *wire.Codec, cols, rows int, title string) *hostSession {
	return &hostSession{
		codec:      codec,
		ring:       protocol.NewRing(protocol.RingCapacity),
		material:   material,
		cfg:        cfg,
		started:    time.Now(),
		cols:       cols,
		rows:       rows,
		title:      title,
		errCh:      make(chan error, 1),
		viewerSeq:  protocol.NewViewerSequenceTracker(),
		outbound:   make(chan outboundMessage, outboundQueueCapacity),
		writerStop: make(chan struct{}),
	}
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
			return fmt.Errorf("连接 relay 失败（HTTP %s）: %w", resp.Status, err)
		}
		return fmt.Errorf("连接 relay 失败: %w", err)
	}
	h.ws = conn
	h.ws.SetReadLimit(1 << 20)

	hello := protocol.Hello{
		V:    protocol.Version,
		T:    "hello",
		Role: "host",
		Auth: protocol.Auth(h.material.OutSecret),
		TTL:  int(h.cfg.TTL / time.Second),
		Name: h.cfg.Name,
	}
	if err := h.writeJSONDirect(hello); err != nil {
		h.close()
		return fmt.Errorf("发送 relay hello 失败: %w", err)
	}

	if err := h.ws.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		h.close()
		return fmt.Errorf("设置 relay 握手期限失败: %w", err)
	}
	messageType, payload, err := h.ws.ReadMessage()
	if err != nil {
		h.close()
		return fmt.Errorf("等待 relay ready 失败: %w", err)
	}
	if messageType != websocket.TextMessage {
		h.close()
		return fmt.Errorf("relay ready 必须是文本 JSON 消息")
	}
	var ready protocol.Ready
	if err := json.Unmarshal(payload, &ready); err != nil {
		h.close()
		return fmt.Errorf("解析 relay ready 失败: %w", err)
	}
	if ready.V != protocol.Version || ready.T != "ready" || ready.Role != "host" {
		h.close()
		return fmt.Errorf("relay 未确认 host 房间")
	}
	if ready.Room != "" && ready.Room != h.material.RoomID {
		h.close()
		return fmt.Errorf("relay ready 返回了错误的房间")
	}
	if err := h.ws.SetReadDeadline(time.Time{}); err != nil {
		h.close()
		return fmt.Errorf("清除 relay 读取期限失败: %w", err)
	}
	return nil
}

func (h *hostSession) startWriter() {
	h.writerMu.Do(func() {
		go func() {
			for {
				select {
				case <-h.writerStop:
					return
				case message := <-h.outbound:
					if err := h.writeMessageDirect(message.messageType, message.payload); err != nil {
						if !h.closed.Load() {
							h.report(fmt.Errorf("发送 relay 消息失败: %w", err))
						}
						return
					}
				}
			}
		}()
	})
}

func (h *hostSession) setPTY(session *pty.Session) {
	h.inputMu.Lock()
	h.pty = session
	h.inputMu.Unlock()
}

func (h *hostSession) Errors() <-chan error {
	return h.errCh
}

func (h *hostSession) setViewerCallback(callback func(int)) {
	h.onViewers = callback
}

func (h *hostSession) readLoop() {
	for {
		messageType, payload, err := h.ws.ReadMessage()
		if err != nil {
			if !h.closed.Load() {
				h.report(fmt.Errorf("relay 连接已断开: %w", err))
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
	case "error":
		h.report(fmt.Errorf("relay 拒绝会话 %s: %s", message.Code, message.Message))
	}
}

func (h *hostSession) handleViewerJoin(viewerID, _ string) {
	if !h.viewerSeq.Join(viewerID) {
		h.report(fmt.Errorf("viewer 身份表已满或收到重复身份，已拒绝新连接"))
		return
	}
	h.streamMu.Lock()
	viewers := h.viewers.Add(1)
	err := h.sendMetaSnapshotLocked(viewerID)
	h.streamMu.Unlock()

	h.notifyViewers(viewers)
	if err != nil {
		h.report(fmt.Errorf("向新 viewer 发送快照失败: %w", err))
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
	if h.onViewers != nil {
		h.onViewers(int(viewers))
	}
}

func (h *hostSession) publishPTY(chunk []byte) error {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()

	h.ring.Write(chunk)
	if h.viewers.Load() <= 0 || h.closed.Load() {
		return nil
	}
	return h.sendOutputJSONLocked(protocol.NewTerm(chunk))
}

func (h *hostSession) resize(cols, rows int) error {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()

	h.cols = cols
	h.rows = rows
	if h.viewers.Load() <= 0 || h.closed.Load() {
		return nil
	}
	return h.sendOutputJSONLocked(h.metaLocked())
}

func (h *hostSession) sendMetaSnapshotLocked(viewerID string) error {
	if h.closed.Load() {
		return net.ErrClosed
	}
	if err := h.sendDirectedOutputJSONLocked(viewerID, h.metaLocked()); err != nil {
		return err
	}
	for _, snapshot := range protocol.SnapshotChunks(h.ring.Snapshot()) {
		if err := h.sendDirectedOutputJSONLocked(viewerID, snapshot); err != nil {
			return err
		}
	}
	return nil
}

func (h *hostSession) sendExit(code int) {
	h.streamMu.Lock()
	defer h.streamMu.Unlock()
	if h.closed.Load() || h.viewers.Load() <= 0 {
		return
	}
	if err := h.sendOutputJSONLocked(protocol.NewExit(code)); err != nil {
		h.report(fmt.Errorf("发送退出状态失败: %w", err))
	}
}

func (h *hostSession) metaLocked() protocol.Meta {
	remaining := h.cfg.TTL - time.Since(h.started)
	ttlSeconds := 0
	if remaining > 0 {
		ttlSeconds = int((remaining + time.Second - 1) / time.Second)
	}
	return protocol.NewMeta(h.cols, h.rows, h.title, ttlSeconds, h.cfg.Writable)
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
		T string `json:"t"`
		D string `json:"d"`
	}
	if err := json.Unmarshal(plaintext, &message); err != nil || message.T != "input" || message.D == "" {
		return
	}
	raw, err := base64.StdEncoding.DecodeString(message.D)
	if err != nil || len(raw) == 0 || len(raw) > wire.MaxInputChunkBytes {
		return
	}

	h.inputMu.Lock()
	defer h.inputMu.Unlock()
	if h.pty == nil {
		return
	}
	_, _ = h.pty.Write(raw)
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
	select {
	case <-h.writerStop:
		return net.ErrClosed
	case h.outbound <- outboundMessage{messageType: messageType, payload: payload}:
		return nil
	default:
		return errOutboundBackpressure
	}
}

func (h *hostSession) writeMessageDirect(messageType int, payload []byte) error {
	h.writeMu.Lock()
	defer h.writeMu.Unlock()
	if h.closed.Load() {
		return net.ErrClosed
	}
	if h.ws == nil {
		return net.ErrClosed
	}
	if err := h.ws.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	return h.ws.WriteMessage(messageType, payload)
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

func (h *hostSession) close() {
	h.closeMu.Do(func() {
		h.closed.Store(true)
		close(h.writerStop)
		if h.ws != nil {
			deadline := time.Now().Add(time.Second)
			_ = h.ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), deadline)
			_ = h.ws.Close()
		}
	})
}
