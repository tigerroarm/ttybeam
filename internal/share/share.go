package share

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/tigerroarm/ttybeam/internal/crypto"
	"github.com/tigerroarm/ttybeam/internal/protocol"
	"github.com/tigerroarm/ttybeam/internal/pty"
	"github.com/tigerroarm/ttybeam/internal/relay"
	"github.com/tigerroarm/ttybeam/internal/ui"
	"golang.org/x/term"
)

type Streams struct {
	In  *os.File
	Out *os.File
	Err io.Writer
}

type jsonSession struct {
	V           int    `json:"v"`
	Status      string `json:"status"`
	Room        string `json:"room"`
	Relay       string `json:"relay"`
	URL         string `json:"url"`
	ReadOnlyURL string `json:"readonly_url"`
	WritableURL string `json:"writable_url,omitempty"`
	Writable    bool   `json:"writable"`
	TTLSeconds  int    `json:"ttl_seconds"`
	Name        string `json:"name"`
}

func Run(ctx context.Context, cfg Config) error {
	return RunWithStreams(ctx, cfg, Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr})
}

func RunWithStreams(ctx context.Context, cfg Config, streams Streams) error {
	if err := cfg.Normalize(); err != nil {
		return err
	}
	if streams.In == nil || streams.Out == nil {
		return fmt.Errorf("ttybeam: standard streams are unavailable")
	}
	if streams.Err == nil {
		streams.Err = streams.Out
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

	size := pty.TerminalSize(streams.In)
	command := cfg.Command
	if len(command) == 0 {
		command = defaultCommand()
	}
	terminal, err := pty.Open(command, os.Environ(), size)
	if err != nil {
		return err
	}
	initialSession, err := newWorkspaceSession(workingTitle(), terminal, int(size.Cols), int(size.Rows), true)
	if err != nil {
		_ = terminal.Kill()
		_ = terminal.Close()
		return err
	}

	session := newHostSession(cfg, material, codec)
	if err := session.addInitialSession(initialSession); err != nil {
		_ = terminal.Kill()
		_ = terminal.Close()
		return err
	}
	endpoint, err := session.connectAny(ctx, endpoints)
	if err != nil {
		session.close()
		_ = terminal.Kill()
		_ = terminal.Close()
		return err
	}
	session.startWriter()
	defer session.close()

	humanOut := io.Writer(streams.Out)
	outTTY := pty.IsTerminal(streams.Out)
	if cfg.JSON {
		humanOut = streams.Err
		outTTY = writerIsTerminal(streams.Err)
	}
	color := outTTY && os.Getenv("NO_COLOR") == ""

	if cfg.JSON {
		if err := writeJSONSession(streams.Out, cfg, material, links, endpoint); err != nil {
			return err
		}
	} else {
		primaryURL := links.ReadOnly
		if cfg.Writable {
			primaryURL = links.Writable
		}
		info := ui.SessionInfo{
			RoomID:      material.RoomID,
			HostName:    cfg.Name,
			Relay:       cfg.RelayURL,
			URL:         primaryURL,
			ReadOnlyURL: links.ReadOnly,
			WritableURL: links.Writable,
			TTL:         cfg.TTL,
			Viewers:     0,
			Writable:    cfg.Writable,
		}
		if err := ui.Render(humanOut, info, ui.Options{
			Color:  color,
			ShowQR: !cfg.NoQR && outTTY,
			Width:  terminalWidth(streams.Out),
		}); err != nil {
			return err
		}
	}

	humanMu := &sync.Mutex{}
	titleOut := windowTitleWriter(streams, cfg.JSON)
	var titleWriter io.Writer
	if titleOut != nil {
		titleWriter = &lockedWriter{mu: humanMu, writer: titleOut}
		ui.SetWindowTitle(titleWriter, 0, cfg.Writable)
		session.setViewerCallback(func(viewers int) {
			ui.SetWindowTitle(titleWriter, viewers, cfg.Writable)
		})
	}

	session.startReader()

	restoreRaw := func() {}
	defer func() {
		restoreRaw()
		if titleWriter != nil {
			ui.RestoreWindowTitle(titleWriter)
		}
	}()

	if pty.IsTerminal(streams.In) {
		state, err := term.MakeRaw(int(streams.In.Fd()))
		if err != nil {
			return localizedErrorf("could not switch the terminal to raw mode: %w", "切换终端 raw mode 失败: %w", err)
		}
		restoreRaw = func() {
			_ = term.Restore(int(streams.In.Fd()), state)
			restoreRaw = func() {}
		}
	}

	localTarget := io.Writer(streams.Out)
	if cfg.JSON {
		localTarget = streams.Err
	}
	localOut := &lockedWriter{mu: humanMu, writer: localTarget}

	stopRequested := make(chan struct{}, 1)
	go session.serveSession(initialSession, localOut)
	go copyLocalInput(streams.In, session, stopRequested, func() {
		printShareLinks(humanOut, humanMu, links, cfg.Writable)
	}, session.RequestExtend)

	resizeCh := make(chan os.Signal, 1)
	signal.Notify(resizeCh, syscall.SIGWINCH)
	defer signal.Stop(resizeCh)
	go handleResizes(streams.In, session, resizeCh)

	timer := time.NewTimer(time.Until(session.deadline()))
	defer timer.Stop()

	exitCode := 0
	var reason string
	var runErr error

loop:
	for {
		select {
		case <-ctx.Done():
			exitCode = 130
			reason = text("received a stop signal", "收到结束信号")
			break loop
		case <-stopRequested:
			exitCode = 130
			reason = text("local stop shortcut", "本地结束快捷键已触发")
			break loop
		case <-timer.C:
			exitCode = 124
			reason = text("share expired", "有效期已到")
			break loop
		case <-session.Extended():
			resetShareTimer(timer, session)
		case waitCode := <-session.InitialEnded():
			if keepShareAfterInitialExit(session, localOut) {
				continue
			}
			exitCode = waitCode
			reason = text("shell exited", "shell 已退出")
			break loop
		case <-session.WorkspaceIdle():
			if !session.claimIdleShutdown() {
				continue
			}
			exitCode = 0
			reason = text("all terminals exited", "所有终端都已退出")
			break loop
		case err := <-session.Errors():
			reconnectCtx, cancel := context.WithCancel(ctx)
			result := make(chan error, 1)
			go func() { result <- session.reconnect(reconnectCtx, endpoints) }()
		reconnectWait:
			for {
				select {
				case <-ctx.Done():
					cancel()
					<-result
					exitCode = 130
					reason = text("received a stop signal", "收到结束信号")
					break loop
				case <-stopRequested:
					cancel()
					<-result
					exitCode = 130
					reason = text("local stop shortcut", "本地结束快捷键已触发")
					break loop
				case <-timer.C:
					cancel()
					<-result
					exitCode = 124
					reason = text("share expired", "有效期已到")
					break loop
				case <-session.Extended():
					resetShareTimer(timer, session)
				case waitCode := <-session.InitialEnded():
					if keepShareAfterInitialExit(session, localOut) {
						continue reconnectWait
					}
					cancel()
					<-result
					exitCode = waitCode
					reason = text("shell exited", "shell 已退出")
					break loop
				case <-session.WorkspaceIdle():
					if !session.claimIdleShutdown() {
						continue reconnectWait
					}
					cancel()
					<-result
					exitCode = 0
					reason = text("all terminals exited", "所有终端都已退出")
					break loop
				case reconnectErr := <-result:
					cancel()
					if reconnectErr != nil {
						runErr = err
						exitCode = 1
						reason = text("relay connection failed", "中继连接异常")
						break loop
					}
					break reconnectWait
				}
			}
		}
	}

	session.finish(reason)

	restoreRaw()
	restoreRaw = func() {}
	if titleWriter != nil {
		ui.RestoreWindowTitle(titleWriter)
	}

	if outTTY {
		humanMu.Lock()
		fmt.Fprintf(humanOut, "\n  %s · %s\n", text("Session ended", "会话已结束"), reason)
		if exitCode != 0 {
			fmt.Fprintf(humanOut, "  %s %d · %s\n",
				text("Status", "状态码"),
				exitCode,
				text("local session ended; the keys are no longer in use",
					"已结束本地会话，密钥不再使用"))
		} else {
			fmt.Fprintln(humanOut, "  "+text(
				"Local session ended; the keys are no longer in use",
				"已结束本地会话，密钥不再使用"))
		}
		humanMu.Unlock()
	}

	if runErr != nil {
		return runErr
	}
	if exitCode != 0 {
		return &ExitError{Code: exitCode}
	}
	return nil
}

func writeJSONSession(w io.Writer, cfg Config, material protocol.Material, links protocol.Links, endpoint string) error {
	url := links.ReadOnly
	if cfg.Writable {
		url = links.Writable
	}
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(jsonSession{
		V:           protocol.Version,
		Status:      "ready",
		Room:        material.RoomID,
		Relay:       endpoint,
		URL:         url,
		ReadOnlyURL: links.ReadOnly,
		WritableURL: links.Writable,
		Writable:    cfg.Writable,
		TTLSeconds:  int(cfg.TTL / time.Second),
		Name:        cfg.Name,
	})
}

func resetShareTimer(timer *time.Timer, host *hostSession) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(time.Until(host.deadline()))
}

func watchExtendShortcut(ctx context.Context, input io.Reader, extend func()) func() {
	return watchAttachShortcuts(ctx, input, nil, nil, extend)
}

// watchAttachShortcuts reads the helper pane without waiting for Enter.
// Ctrl-] stops the share, Ctrl-^ reprints the links, and Ctrl-_ extends it.
func watchAttachShortcuts(ctx context.Context, input io.Reader, stop chan<- struct{}, reprint func(), extend func()) func() {
	if input == nil {
		return func() {}
	}
	restore := enableImmediateInput(input)
	go func() {
		buffer := make([]byte, 256)
		for {
			if ctx.Err() != nil {
				return
			}
			n, err := input.Read(buffer)
			for _, b := range buffer[:n] {
				switch b {
				case 0x1d:
					if stop != nil {
						select {
						case stop <- struct{}{}:
						default:
						}
					}
					return
				case 0x1e:
					if reprint != nil {
						reprint()
					}
				case 0x1f:
					if extend != nil {
						extend()
					}
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return restore
}

func keepShareAfterInitialExit(session *hostSession, localOut io.Writer) bool {
	session.noteInitialGone()
	if !session.HasLiveSessions() {
		return false
	}
	if localOut != nil {
		_, _ = fmt.Fprintf(localOut, "\r\n%s\r\n", text(
			"The first shell exited. Other terminals are still shared. Press Ctrl-] to end the share.",
			"第一个 shell 已退出。其他终端仍在分享。按 Ctrl-] 结束分享。",
		))
	}
	return true
}

func copyLocalInput(input io.Reader, host *hostSession, stop chan<- struct{}, reprint func(), extend func()) {
	buffer := make([]byte, 4096)
	for {
		n, err := input.Read(buffer)
		if n > 0 {
			remaining := buffer[:n]
			for len(remaining) > 0 {
				forward, shouldStop, shouldReprint, shouldCycle, shouldExtend := splitLocalInput(remaining)
				if len(forward) > 0 {
					host.writeLocalInput(forward)
				}
				if shouldCycle {
					host.cycleLocalFocus()
					remaining = remaining[len(forward)+1:]
					continue
				}
				if shouldExtend {
					if extend != nil {
						extend()
					}
					remaining = remaining[len(forward)+1:]
					continue
				}
				if shouldReprint {
					if reprint != nil {
						reprint()
					}
					remaining = remaining[len(forward)+1:]
					continue
				}
				if shouldStop {
					select {
					case stop <- struct{}{}:
					default:
					}
					return
				}
				break
			}
		}
		if err != nil {
			return
		}
	}
}

func splitLocalInput(data []byte) ([]byte, bool, bool, bool, bool) {
	stopAt := bytes.IndexByte(data, 0x1d)
	reprintAt := bytes.IndexByte(data, 0x1e)
	cycleAt := bytes.IndexByte(data, 0x1c)
	extendAt := bytes.IndexByte(data, 0x1f)
	next := -1
	kind := ""
	for _, candidate := range []struct {
		at   int
		kind string
	}{{stopAt, "stop"}, {reprintAt, "reprint"}, {cycleAt, "cycle"}, {extendAt, "extend"}} {
		if candidate.at >= 0 && (next < 0 || candidate.at < next) {
			next = candidate.at
			kind = candidate.kind
		}
	}
	if next < 0 {
		return data, false, false, false, false
	}
	return data[:next], kind == "stop", kind == "reprint", kind == "cycle", kind == "extend"
}

func printShareLinks(out io.Writer, mu *sync.Mutex, links protocol.Links, writable bool) {
	if out == nil {
		return
	}
	if mu != nil {
		mu.Lock()
		defer mu.Unlock()
	}
	fmt.Fprint(out, "\r\n")
	if writable && links.Writable != "" {
		fmt.Fprintf(out, "  %s\r\n  %s\r\n", text("Workspace link · writable", "工作区链接 · 可操作"), links.Writable)
	}
	if links.ReadOnly != "" {
		fmt.Fprintf(out, "  %s\r\n  %s\r\n", text("Read-only link", "只读链接"), links.ReadOnly)
	}
}

func handleResizes(input *os.File, host *hostSession, signals <-chan os.Signal) {
	last := pty.TerminalSize(input)
	for range signals {
		size := pty.TerminalSize(input)
		if size == last {
			continue
		}
		last = size
		if err := host.resizeLocalSessions(int(size.Cols), int(size.Rows)); err != nil {
			host.report(err)
			return
		}
	}
}

func defaultCommand() []string {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	return []string{shell}
}

func workingTitle() string {
	cwd, err := os.Getwd()
	if err != nil {
		return text("Terminal", "终端")
	}
	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		if cwd == home {
			return "~"
		}
		if strings.HasPrefix(cwd, home+string(filepath.Separator)) {
			return "~" + strings.TrimPrefix(cwd, home)
		}
	}
	return cwd
}

func writerIsTerminal(w io.Writer) bool {
	file, ok := w.(*os.File)
	return ok && pty.IsTerminal(file)
}

func windowTitleWriter(streams Streams, asJSON bool) *os.File {
	if asJSON {
		if file, ok := streams.Err.(*os.File); ok && pty.IsTerminal(file) {
			return file
		}
		return nil
	}
	if pty.IsTerminal(streams.Out) {
		return streams.Out
	}
	return nil
}

func terminalWidth(file *os.File) int {
	size := pty.TerminalSize(file)
	return int(size.Cols)
}

type lockedWriter struct {
	mu     *sync.Mutex
	writer io.Writer
}

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writer.Write(p)
}
