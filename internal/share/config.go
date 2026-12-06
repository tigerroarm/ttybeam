package share

import (
	"fmt"
	"time"

	"github.com/tigerroarm/ttybeam/internal/protocol"
	"github.com/tigerroarm/ttybeam/internal/relay"
)

const Product = "TTYBeam"

type Config struct {
	RelayURL  string
	ViewerURL string
	TTL       time.Duration
	Name      string
	Writable  bool
	NoQR      bool
	JSON      bool
	Command   []string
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
		return fmt.Errorf("TTL 必须在 1 秒到 2 小时之间")
	}
	if c.Name == "" {
		c.Name = "TTYBeam 主机"
	}
	return nil
}

type ExitError struct {
	Code int
}

func (e *ExitError) Error() string {
	return fmt.Sprintf("终端会话以状态 %d 结束", e.Code)
}
