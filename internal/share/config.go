package share

import (
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/tigerroarm/ttybeam/internal/protocol"
	"github.com/tigerroarm/ttybeam/internal/relay"
)

const maxRelayNameLength = 128

const Product = "TTYBeam"

type Config struct {
	RelayURL          string
	ViewerURL         string
	TTL               time.Duration
	Name              string
	Writable          bool
	NoQR              bool
	JSON              bool
	Command           []string
	NewSessionCommand []string
}

func (c Config) commandForNewSession() []string {
	if len(c.NewSessionCommand) > 0 {
		return append([]string(nil), c.NewSessionCommand...)
	}
	return defaultCommand()
}

type WaveConfig struct {
	WorkspaceID  string
	Exclude      []string
	SnapshotSize int64
}

type WaveJoinConfig struct {
	URL   string
	Split string
}

func (c *Config) Normalize() error {
	if c.RelayURL == "" {
		c.RelayURL = relay.DefaultURL
	}
	if c.ViewerURL == "" {
		c.ViewerURL = protocol.DefaultViewerBase
	}
	if c.TTL == 0 {
		c.TTL = protocol.DefaultTTLSeconds * time.Second
	}
	if c.TTL < time.Second || c.TTL > protocol.MaxTTLSeconds*time.Second {
		return localizedError("TTL must be between 1 second and 2 hours", "TTL 必须在 1 秒到 2 小时之间")
	}
	c.TTL = c.TTL.Truncate(time.Second)
	if c.TTL < time.Second {
		c.TTL = time.Second
	}
	if c.Name == "" {
		c.Name = "TTYBeam host"
	}
	if relayNameTooLong(c.Name) {
		return localizedError("host name must be at most 128 characters", "主机名称最多 128 个字符")
	}
	return nil
}

func relayNameTooLong(name string) bool {
	if utf8.RuneCountInString(name) > maxRelayNameLength {
		return true
	}
	units := 0
	for _, r := range name {
		if r > 0xFFFF {
			units += 2
		} else {
			units++
		}
		if units > maxRelayNameLength {
			return true
		}
	}
	return false
}

type ExitError struct {
	Code int
}

func (e *ExitError) Error() string {
	return text(
		fmt.Sprintf("terminal session ended with status %d", e.Code),
		fmt.Sprintf("终端会话以状态 %d 结束", e.Code),
	)
}
