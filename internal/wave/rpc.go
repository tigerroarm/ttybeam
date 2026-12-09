// Package wave contains the small, version-pinned subset of Wave's local RPC
// protocol that TTYBeam needs. It talks to Wave over its Unix domain socket and
// never forwards WAVETERM_JWT to a viewer or relay.
package wave

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	controlRoute   = "$control"
	defaultTimeout = 10 * time.Second
	maxRPCFrame    = 16 << 20
)

// Claims is the unverified local routing part of WAVETERM_JWT. Wave performs
// signature validation when TTYBeam authenticates; we only need the socket path
// before that handshake.
type Claims struct {
	Socket  string `json:"sock"`
	BlockID string `json:"blockid,omitempty"`
	RouteID string `json:"routeid,omitempty"`
	Router  bool   `json:"router,omitempty"`
}

func ParseClaims(token string) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, localizedError("WAVETERM_JWT is not a valid JWT", "WAVETERM_JWT 格式不正确")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		payload, err = base64.URLEncoding.DecodeString(parts[1])
	}
	if err != nil {
		return nil, localizedErrorf("could not read WAVETERM_JWT: %w", "读取 WAVETERM_JWT 失败: %w", err)
	}
	var claims Claims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, localizedErrorf("could not parse WAVETERM_JWT: %w", "解析 WAVETERM_JWT 失败: %w", err)
	}
	if claims.Socket == "" {
		return nil, localizedError("WAVETERM_JWT does not contain a Wave socket path", "WAVETERM_JWT 里没有 Wave socket 路径")
	}
	socketPath, err := expandHome(claims.Socket)
	if err != nil {
		return nil, err
	}
	claims.Socket = socketPath
	return &claims, nil
}

func expandHome(path string) (string, error) {
	if path == "~" {
		return os.UserHomeDir()
	}
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", localizedErrorf("could not find the user home directory: %w", "读取用户目录失败: %w", err)
		}
		return filepath.Join(home, path[2:]), nil
	}
	return path, nil
}

type rpcMessage struct {
	Command string          `json:"command,omitempty"`
	ReqID   string          `json:"reqid,omitempty"`
	ResID   string          `json:"resid,omitempty"`
	Timeout int64           `json:"timeout,omitempty"`
	Route   string          `json:"route,omitempty"`
	Source  string          `json:"source,omitempty"`
	Cont    bool            `json:"cont,omitempty"`
	Error   string          `json:"error,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// Event is an eventrecv packet emitted by Wave after Subscribe.
type Event struct {
	Event  string          `json:"event"`
	Scopes []string        `json:"scopes,omitempty"`
	Data   json.RawMessage `json:"data,omitempty"`
}

type Client struct {
	conn    net.Conn
	reader  *bufio.Reader
	claims  Claims
	routeID string

	writeMu sync.Mutex

	pendingMu sync.Mutex
	pending   map[string]chan rpcMessage

	subMu         sync.Mutex
	subscriptions map[string][]string

	events  chan Event
	errCh   chan error
	done    chan struct{}
	closeMu sync.Once
}

func Dial(ctx context.Context, token string) (*Client, error) {
	claims, err := ParseClaims(token)
	if err != nil {
		return nil, err
	}
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", claims.Socket)
	if err != nil {
		return nil, localizedErrorf("could not connect to Wave (%s): %w", "连接 Wave 失败（%s）: %w", claims.Socket, err)
	}
	client := &Client{
		conn:          conn,
		reader:        bufio.NewReaderSize(conn, 256<<10),
		claims:        *claims,
		pending:       make(map[string]chan rpcMessage),
		subscriptions: make(map[string][]string),
		events:        make(chan Event, 256),
		errCh:         make(chan error, 1),
		done:          make(chan struct{}),
	}
	go client.readLoop()
	if err := client.authenticate(ctx, token); err != nil {
		_ = client.Close()
		return nil, err
	}
	return client, nil
}

func (c *Client) RouteID() string {
	return c.routeID
}

func (c *Client) Events() <-chan Event {
	return c.events
}

func (c *Client) Errors() <-chan error {
	return c.errCh
}

func (c *Client) authenticate(ctx context.Context, token string) error {
	var result struct {
		RouteID string `json:"routeid"`
	}
	if err := c.call(ctx, "authenticate", token, &result, controlRoute, defaultTimeout); err != nil {
		return localizedErrorf("authentication failed: Wave rejected WAVETERM_JWT: %w", "认证失败：Wave 拒绝了 WAVETERM_JWT: %w", err)
	}
	if result.RouteID == "" {
		return localizedError("the local Wave RPC did not return a route ID", "本地 Wave RPC 没有返回路由 ID")
	}
	c.routeID = result.RouteID
	return nil
}

func (c *Client) readLoop() {
	defer close(c.done)
	defer close(c.events)
	for {
		line, err := c.reader.ReadBytes('\n')
		if len(line) > maxRPCFrame {
			c.report(localizedError("a Wave RPC message exceeded 16 MiB", "单条 Wave RPC 消息超过 16 MiB"))
			return
		}
		if len(line) > 0 {
			line = bytes.TrimSpace(line)
			if len(line) > 0 {
				c.handleMessage(line)
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				c.report(localizedErrorf("could not read Wave RPC: %w", "读取 Wave RPC 失败: %w", err))
			}
			c.failPending(err)
			return
		}
	}
}

func (c *Client) handleMessage(line []byte) {
	var message rpcMessage
	if err := json.Unmarshal(line, &message); err != nil {
		c.report(localizedErrorf("could not parse a Wave RPC message: %w", "解析 Wave RPC 消息失败: %w", err))
		return
	}
	if message.Command == "eventrecv" {
		var event Event
		if err := json.Unmarshal(message.Data, &event); err != nil {
			c.report(localizedErrorf("could not parse a Wave event: %w", "解析 Wave 事件失败: %w", err))
			return
		}
		select {
		case c.events <- event:
		default:
			c.report(localizedError("the event queue is full; one Wave event was dropped", "事件队列已满，已丢弃一条 Wave 事件"))
		}
		return
	}
	if message.ResID == "" {
		return
	}
	c.pendingMu.Lock()
	responseCh := c.pending[message.ResID]
	if responseCh != nil {
		delete(c.pending, message.ResID)
	}
	c.pendingMu.Unlock()
	if responseCh != nil {
		responseCh <- message
	}
}

func (c *Client) call(
	ctx context.Context,
	command string,
	data any,
	result any,
	route string,
	timeout time.Duration,
) error {
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	reqID, err := requestID()
	if err != nil {
		return err
	}
	rawData, err := json.Marshal(data)
	if err != nil {
		return localizedErrorf("could not encode Wave RPC %s: %w", "编码 Wave RPC %s 失败: %w", command, err)
	}
	message := rpcMessage{
		Command: command,
		ReqID:   reqID,
		Timeout: timeout.Milliseconds(),
		Route:   route,
		Data:    rawData,
	}
	responseCh := make(chan rpcMessage, 1)
	c.pendingMu.Lock()
	c.pending[reqID] = responseCh
	c.pendingMu.Unlock()
	defer func() {
		c.pendingMu.Lock()
		delete(c.pending, reqID)
		c.pendingMu.Unlock()
	}()

	if err := c.write(message); err != nil {
		return err
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.done:
		return localizedError("the local Wave RPC connection closed", "本地 Wave RPC 连接已断开")
	case <-timer.C:
		return localizedErrorf("timed out waiting for Wave RPC %s", "等待 Wave RPC %s 响应超时", command)
	case response := <-responseCh:
		if response.Error != "" {
			return errors.New(response.Error)
		}
		if result == nil || len(response.Data) == 0 || string(response.Data) == "null" {
			return nil
		}
		if err := json.Unmarshal(response.Data, result); err != nil {
			return localizedErrorf("could not parse the Wave RPC %s response: %w", "解析 Wave RPC %s 返回失败: %w", command, err)
		}
		return nil
	}
}

func (c *Client) write(message rpcMessage) error {
	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	for len(payload) > 0 {
		written, err := c.conn.Write(payload)
		if err != nil {
			return localizedErrorf("could not write Wave RPC: %w", "写入 Wave RPC 失败: %w", err)
		}
		payload = payload[written:]
	}
	return nil
}

func (c *Client) failPending(cause error) {
	if cause == nil {
		cause = localizedError("the local Wave RPC is closed", "本地 Wave RPC 已关闭")
	}
	c.pendingMu.Lock()
	pending := c.pending
	c.pending = make(map[string]chan rpcMessage)
	c.pendingMu.Unlock()
	for _, responseCh := range pending {
		select {
		case responseCh <- rpcMessage{Error: cause.Error()}:
		default:
		}
	}
}

func (c *Client) report(err error) {
	if err == nil {
		return
	}
	select {
	case c.errCh <- err:
	default:
	}
}

func (c *Client) Close() error {
	var err error
	c.closeMu.Do(func() {
		err = c.conn.Close()
	})
	return err
}

func requestID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", localizedErrorf("could not generate a Wave RPC request ID: %w", "生成 Wave RPC 请求号失败: %w", err)
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	return fmt.Sprintf(
		"%08x-%04x-%04x-%04x-%012x",
		raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16],
	), nil
}
