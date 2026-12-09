package pty

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	creackpty "github.com/creack/pty"
	"golang.org/x/term"
)

type Size struct {
	Cols uint16
	Rows uint16
}

const maxDimension = 1<<16 - 1

func SizeFromInts(cols, rows int) Size {
	return Size{
		Cols: clampDimension(cols, 80),
		Rows: clampDimension(rows, 24),
	}
}

func clampDimension(value int, fallback uint16) uint16 {
	if value <= 0 || value > maxDimension {
		return fallback
	}
	return uint16(value) // #nosec G115 -- value is bounds-checked above.
}

type Session struct {
	cmd  *exec.Cmd
	file *os.File
}

func Open(argv, environment []string, size Size) (*Session, error) {
	if len(argv) == 0 || argv[0] == "" {
		return nil, errors.New("ttybeam: no command to start")
	}
	if environment == nil {
		environment = os.Environ()
	}
	environment = setEnv(environment, "TERM", "xterm-256color")

	cmd := exec.Command(argv[0], argv[1:]...) // #nosec G204 -- TTYBeam runs the command requested by its user.
	cmd.Env = environment
	file, err := creackpty.Start(cmd)
	if err != nil {
		return nil, fmt.Errorf("ttybeam: start pty: %w", err)
	}

	session := &Session{cmd: cmd, file: file}
	if size.Cols > 0 && size.Rows > 0 {
		if err := session.Resize(size); err != nil {
			_ = file.Close()
			_ = cmd.Process.Kill()
			return nil, err
		}
	}
	return session, nil
}

func (s *Session) File() *os.File {
	return s.file
}

func (s *Session) PID() int {
	return s.cmd.Process.Pid
}

func (s *Session) Read(p []byte) (int, error) {
	return s.file.Read(p)
}

func (s *Session) Write(p []byte) (int, error) {
	return s.file.Write(p)
}

func (s *Session) Resize(size Size) error {
	if size.Cols == 0 || size.Rows == 0 {
		return nil
	}
	if err := creackpty.Setsize(s.file, &creackpty.Winsize{
		Cols: size.Cols,
		Rows: size.Rows,
	}); err != nil {
		return fmt.Errorf("ttybeam: resize pty: %w", err)
	}
	return nil
}

func (s *Session) Wait() int {
	err := s.cmd.Wait()
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return 1
}

func (s *Session) Signal(signal os.Signal) error {
	if s.cmd.Process == nil {
		return nil
	}
	return s.cmd.Process.Signal(signal)
}

func (s *Session) Kill() error {
	if s.cmd.Process == nil {
		return nil
	}
	err := s.cmd.Process.Kill()
	if errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	return err
}

func (s *Session) Close() error {
	if s.file == nil {
		return nil
	}
	err := s.file.Close()
	if errors.Is(err, os.ErrClosed) {
		return nil
	}
	return err
}

func TerminalSize(file *os.File) Size {
	if file == nil || !term.IsTerminal(int(file.Fd())) {
		return Size{Cols: 80, Rows: 24}
	}
	cols, rows, err := term.GetSize(int(file.Fd()))
	if err != nil || cols <= 0 || rows <= 0 {
		return Size{Cols: 80, Rows: 24}
	}
	return SizeFromInts(cols, rows)
}

func IsTerminal(file *os.File) bool {
	return file != nil && term.IsTerminal(int(file.Fd()))
}

func setEnv(environment []string, key, value string) []string {
	prefix := key + "="
	result := make([]string, 0, len(environment)+1)
	replaced := false
	for _, item := range environment {
		if strings.HasPrefix(item, prefix) {
			if !replaced {
				result = append(result, prefix+value)
				replaced = true
			}
			continue
		}
		result = append(result, item)
	}
	if !replaced {
		result = append(result, prefix+value)
	}
	return result
}
