package share

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
	endpoint, err := relay.Endpoint(cfg.RelayURL, material.RoomID)
	if err != nil {
		return err
	}

	size := pty.TerminalSize(streams.In)
	session := newHostSession(cfg, material, codec, int(size.Cols), int(size.Rows), workingTitle())
	if err := session.connect(ctx, endpoint); err != nil {
		return err
	}
	session.startWriter()
	defer session.close()

	command := cfg.Command
	if len(command) == 0 {
		command = defaultCommand()
	}
	terminal, err := pty.Open(command, os.Environ(), size)
	if err != nil {
		return err
	}
	defer terminal.Close()
	session.setPTY(terminal)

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
		info := ui.SessionInfo{
			RoomID:      material.RoomID,
			HostName:    cfg.Name,
			Relay:       cfg.RelayURL,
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

	go session.readLoop()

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
			return fmt.Errorf("切换终端 raw mode 失败: %w", err)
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

	outputDone := make(chan error, 1)
	outputStopped := make(chan struct{})
	stopRequested := make(chan struct{}, 1)
	go copyPTYOutput(terminal, localOut, session, outputDone, outputStopped)
	go copyLocalInput(streams.In, terminal, session, stopRequested)

	waitCh := make(chan int, 1)
	go func() {
		waitCh <- terminal.Wait()
	}()

	resizeCh := make(chan os.Signal, 1)
	signal.Notify(resizeCh, syscall.SIGWINCH)
	defer signal.Stop(resizeCh)
	go handleResizes(streams.In, terminal, session, resizeCh)

	timer := time.NewTimer(time.Until(session.started.Add(cfg.TTL)))
	defer timer.Stop()

	exitCode := 0
	reason := "会话结束"
	var runErr error

	select {
	case <-ctx.Done():
		exitCode = 130
		reason = "收到结束信号"
	case <-stopRequested:
		exitCode = 130
		reason = "本地结束快捷键已触发"
	case <-timer.C:
		exitCode = 124
		reason = "有效期已到"
	case waitCode := <-waitCh:
		exitCode = waitCode
		reason = "shell 已退出"
	case err := <-outputDone:
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, syscall.EIO) {
			runErr = fmt.Errorf("读取 PTY 失败: %w", err)
			exitCode = 1
			reason = "PTY 已断开"
		} else {
			select {
			case waitCode := <-waitCh:
				exitCode = waitCode
			case <-time.After(2 * time.Second):
				exitCode = 1
			}
			reason = "shell 已退出"
		}
	case err := <-session.Errors():
		runErr = err
		exitCode = 1
		reason = "relay 连接异常"
	}

	session.sendExit(exitCode)
	_ = terminal.Signal(syscall.SIGHUP)
	_ = terminal.Kill()
	_ = terminal.Close()
	session.close()
	select {
	case <-outputStopped:
	case <-time.After(time.Second):
	}

	restoreRaw()
	restoreRaw = func() {}
	if titleWriter != nil {
		ui.RestoreWindowTitle(titleWriter)
	}

	if outTTY {
		humanMu.Lock()
		fmt.Fprintf(humanOut, "\n  会话已结束 · %s\n", reason)
		if exitCode != 0 {
			fmt.Fprintf(humanOut, "  状态码 %d · 已结束本地会话，密钥不再使用\n", exitCode)
		} else {
			fmt.Fprintln(humanOut, "  已结束本地会话，密钥不再使用")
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
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(jsonSession{
		V:           protocol.Version,
		Status:      "ready",
		Room:        material.RoomID,
		Relay:       endpoint,
		ReadOnlyURL: links.ReadOnly,
		WritableURL: links.Writable,
		Writable:    cfg.Writable,
		TTLSeconds:  int(cfg.TTL / time.Second),
		Name:        cfg.Name,
	})
}

func copyPTYOutput(session *pty.Session, localOut io.Writer, host *hostSession, done chan<- error, stopped chan<- struct{}) {
	defer close(stopped)
	buffer := make([]byte, 32*1024)
	for {
		n, err := session.Read(buffer)
		if n > 0 {
			chunk := append([]byte(nil), buffer[:n]...)
			if _, writeErr := localOut.Write(chunk); writeErr != nil {
				done <- writeErr
				return
			}
			if publishErr := host.publishPTY(chunk); publishErr != nil {
				done <- publishErr
				return
			}
		}
		if err != nil {
			done <- err
			return
		}
	}
}

func copyLocalInput(input io.Reader, terminal *pty.Session, host *hostSession, stop chan<- struct{}) {
	buffer := make([]byte, 4096)
	for {
		n, err := input.Read(buffer)
		if n > 0 {
			forward, shouldStop := splitLocalInput(buffer[:n])
			if len(forward) > 0 {
				host.inputMu.Lock()
				_, _ = terminal.Write(forward)
				host.inputMu.Unlock()
			}
			if shouldStop {
				select {
				case stop <- struct{}{}:
				default:
				}
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func splitLocalInput(data []byte) ([]byte, bool) {
	index := bytes.IndexByte(data, 0x1d)
	if index < 0 {
		return data, false
	}
	return data[:index], true
}

func handleResizes(input *os.File, terminal *pty.Session, host *hostSession, signals <-chan os.Signal) {
	last := pty.TerminalSize(input)
	for range signals {
		size := pty.TerminalSize(input)
		if size == last {
			continue
		}
		last = size
		if err := terminal.Resize(size); err != nil {
			host.report(err)
			return
		}
		if err := host.resize(int(size.Cols), int(size.Rows)); err != nil {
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
		return "终端"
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
