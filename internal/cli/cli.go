package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/tigerroarm/ttybeam/internal/protocol"
	"github.com/tigerroarm/ttybeam/internal/relay"
	"github.com/tigerroarm/ttybeam/internal/share"
)

var Version = "0.1.0"

type action int

const (
	actionRun action = iota
	actionHelp
	actionVersion
)

type parsedArgs struct {
	cfg         share.Config
	action      action
	commandName string
}

func Run(args []string, stdout, stderr io.Writer) int {
	getenv := func(key string) string { return os.Getenv(key) }
	parsed, err := parseArgs(args, getenv, defaultHostName())
	if err != nil {
		fmt.Fprintf(stderr, "ttybeam: %v\n\n", err)
		fmt.Fprint(stderr, usage(parsed.commandName))
		return 2
	}

	switch parsed.action {
	case actionHelp:
		fmt.Fprint(stdout, usage(parsed.commandName))
		return 0
	case actionVersion:
		fmt.Fprintf(stdout, "TTYBeam %s\n", Version)
		return 0
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()

	err = share.Run(ctx, parsed.cfg)
	if err == nil {
		return 0
	}
	var exitErr *share.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.Code
	}
	if errors.Is(err, context.Canceled) {
		return 130
	}
	fmt.Fprintf(stderr, "ttybeam: %v\n", err)
	return 1
}

func parseArgs(args []string, getenv func(string) string, hostName string) (parsedArgs, error) {
	result := parsedArgs{commandName: "ttybeam"}
	if len(args) > 0 {
		switch args[0] {
		case "help", "-h", "--help":
			result.action = actionHelp
			return result, nil
		case "version", "-v", "--version":
			result.action = actionVersion
			return result, nil
		case "share", "host":
			result.commandName = args[0]
			args = args[1:]
		}
	}

	relayBase := getenv("TTYBEAM_RELAY")
	if relayBase == "" {
		relayBase = relay.DefaultURL
	}
	viewerBase := getenv("TTYBEAM_VIEWER")
	if viewerBase == "" {
		viewerBase = protocol.DefaultViewerBase
	}

	cfg := share.Config{
		RelayURL:  relayBase,
		ViewerURL: viewerBase,
		TTL:       protocol.DefaultTTLSeconds * time.Second,
		Name:      hostName,
	}

	var (
		writableFlag bool
		readOnlyFlag bool
		noQRFlag     bool
		jsonFlag     bool
	)
	fs := flag.NewFlagSet("ttybeam "+result.commandName, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&cfg.RelayURL, "relay", cfg.RelayURL, "relay WebSocket 地址")
	fs.Var(&ttlValue{target: &cfg.TTL}, "ttl", "会话有效期（30m、1800s 或秒数，最大 2h）")
	fs.StringVar(&cfg.Name, "name", cfg.Name, "relay 中显示的主机名称")
	fs.BoolVar(&readOnlyFlag, "read-only", false, "只读模式（默认；不可与 --writable 同用）")
	fs.BoolVar(&writableFlag, "writable", false, "生成可输入协作链接；等同于交出当前 shell 权限")
	fs.BoolVar(&noQRFlag, "no-qr", false, "不显示终端二维码")
	fs.BoolVar(&jsonFlag, "json", false, "向 stdout 输出单行机器可读 JSON")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			result.action = actionHelp
			return result, nil
		}
		return result, err
	}
	if readOnlyFlag && writableFlag {
		return result, fmt.Errorf("--read-only 与 --writable 不能同时使用")
	}
	if cfg.TTL < time.Second || cfg.TTL > protocol.MaxTTLSeconds*time.Second {
		return result, fmt.Errorf("--ttl 必须在 1 秒到 2 小时之间")
	}

	cfg.Writable = writableFlag && !readOnlyFlag
	cfg.NoQR = noQRFlag
	cfg.JSON = jsonFlag
	cfg.Command = append([]string(nil), fs.Args()...)
	result.cfg = cfg
	return result, nil
}

type ttlValue struct {
	target *time.Duration
}

func (v *ttlValue) String() string {
	if v == nil || v.target == nil {
		return ""
	}
	return v.target.String()
}

func (v *ttlValue) Set(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("TTL 不能为空")
	}
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
		if seconds <= 0 {
			return fmt.Errorf("TTL 必须大于 0")
		}
		*v.target = time.Duration(seconds) * time.Second
		return nil
	}
	duration, err := time.ParseDuration(value)
	if err != nil {
		return fmt.Errorf("无法解析 TTL %q", value)
	}
	if duration <= 0 {
		return fmt.Errorf("TTL 必须大于 0")
	}
	*v.target = duration
	return nil
}

func usage(command string) string {
	commandLabel := command
	if commandLabel == "" {
		commandLabel = "ttybeam"
	}
	return fmt.Sprintf(`TTYBeam
新开一个终端会话，生成可在另一台设备打开的链接。

用法:
  ttybeam share [flags] [--] [命令 [参数...]]
  ttybeam host  [flags] [--] [命令 [参数...]]   # share 的别名
  ttybeam [flags] [--] [命令 [参数...]]

默认启动 $SHELL，并且只生成只读链接。只有显式加 --writable 才会创建
in_secret 和协作链接；该链接等同于把当前 shell 权限交给对方。

选项:
  --relay <url>     relay WebSocket 地址（默认环境变量 TTYBEAM_RELAY）
  --ttl <时长>      有效期，如 30m、1800s、45；默认 30m，最大 2h
  --name <名称>     relay 中显示的主机名称
  --read-only       强制只读（默认行为）
  --writable        开启协作链接；高风险，只发给信任的人
  --no-qr           不显示只读链接二维码
  --json            向 stdout 输出单行机器可读 JSON
  -h, --help        显示本帮助

环境变量:
  TTYBEAM_RELAY     relay 地址
  TTYBEAM_VIEWER    viewer 站点，默认 %s

命令示例:
  ttybeam
  ttybeam -- bash -l
  ttybeam share --writable -- vim

当前启动命令: %s
`, protocol.DefaultViewerBase, commandLabel)
}

func defaultHostName() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "未知主机"
	} else {
		host = strings.TrimSuffix(host, ".local")
	}
	user := os.Getenv("USER")
	if user == "" {
		return host
	}
	return fmt.Sprintf("%s 的 %s", user, host)
}
