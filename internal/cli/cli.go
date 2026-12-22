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

var Version = "0.3.5"

type action int

const (
	actionRun action = iota
	actionHelp
	actionVersion
)

type runMode int

const (
	modeShare runMode = iota
	modeWaveShare
	modeWaveJoin
)

type parsedArgs struct {
	cfg         share.Config
	wave        share.WaveConfig
	join        share.WaveJoinConfig
	action      action
	commandName string
	mode        runMode
	language    string
}

func Run(args []string, stdout, stderr io.Writer) int {
	getenv := func(key string) string { return os.Getenv(key) }
	parsed, err := parseArgs(args, getenv, defaultHostName())
	if err != nil {
		fmt.Fprintf(stderr, "ttybeam: %v\n\n", err)
		fmt.Fprint(stderr, usage(parsed.language))
		return 2
	}

	switch parsed.action {
	case actionHelp:
		if parsed.mode == modeWaveJoin {
			fmt.Fprint(stdout, waveJoinUsage(parsed.language))
			return 0
		}
		fmt.Fprint(stdout, usage(parsed.language))
		return 0
	case actionVersion:
		fmt.Fprintf(stdout, "TTYBeam %s\n", Version)
		return 0
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()

	switch parsed.mode {
	case modeWaveShare:
		streams := share.Streams{
			In:  os.Stdin,
			Out: os.Stdout,
			Err: stderr,
		}
		if strings.TrimSpace(os.Getenv("WAVETERM_JWT")) == "" && strings.TrimSpace(os.Getenv("TMUX")) != "" {
			err = share.RunTmux(ctx, parsed.cfg, parsed.wave, streams)
		} else {
			err = share.RunWave(ctx, parsed.cfg, parsed.wave, streams)
		}
	case modeWaveJoin:
		err = share.RunWaveJoin(ctx, parsed.join, share.Streams{
			In:  os.Stdin,
			Out: os.Stdout,
			Err: stderr,
		})
	default:
		err = share.Run(ctx, parsed.cfg)
	}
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
	result := parsedArgs{commandName: "ttybeam", language: languageFromEnv(getenv)}
	if len(args) > 0 {
		switch args[0] {
		case "help", "-h", "--help":
			result.action = actionHelp
			return result, nil
		case "version", "-v", "--version":
			result.action = actionVersion
			return result, nil
		case "attach":
			result.commandName = "attach"
			for _, arg := range args[1:] {
				if arg == "--shell" || strings.HasPrefix(arg, "--shell=") {
					return result, fmt.Errorf("%s", tr(result.language,
						"attach does not start a shell; it attaches terminals already running in tmux or Wave",
						"attach 不会启动 shell；它接入 tmux 或 Wave 里已经打开的终端"))
				}
			}
			return parseWaveShareArgs(result, args[1:], getenv, hostName)
		case "wave":
			return parseWaveArgs(args[1:], getenv, hostName)
		case "share", "host":
			result.commandName = args[0]
			args = args[1:]
		}
	}
	return parseShareArgs(result, args, getenv, hostName)
}

func parseShareArgs(result parsedArgs, args []string, getenv func(string) string, hostName string) (parsedArgs, error) {
	lang := result.language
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
		Writable:  true,
	}

	var (
		writableFlag bool
		readOnlyFlag bool
		noQRFlag     bool
		jsonFlag     bool
		shellFlag    string
	)
	fs := flag.NewFlagSet("ttybeam "+result.commandName, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&cfg.RelayURL, "relay", cfg.RelayURL, tr(lang, "relay WebSocket URL", "中继 WebSocket 地址"))
	fs.Var(&ttlValue{target: &cfg.TTL, language: lang}, "ttl",
		tr(lang, "share lifetime (30m, 1800s, or seconds; max 2h)", "会话有效期（30m、1800s 或秒数，最大 2h）"))
	fs.StringVar(&cfg.Name, "name", cfg.Name, tr(lang, "host name shown by the relay", "中继里显示的主机名称"))
	fs.BoolVar(&readOnlyFlag, "read-only", false, tr(lang, "watch only; block remote input", "只看终端，不开放远程输入"))
	fs.BoolVar(&writableFlag, "writable", false, tr(lang, "allow remote control (default)", "允许远程操作工作区（默认）"))
	fs.StringVar(&shellFlag, "shell", "",
		tr(lang, "shell to start, such as bash, zsh, or fish", "启动的 shell，例如 bash、zsh 或 fish"))
	fs.BoolVar(&noQRFlag, "no-qr", false, tr(lang, "do not print a QR code", "不显示终端二维码"))
	fs.BoolVar(&jsonFlag, "json", false, tr(lang, "print one machine-readable JSON line to stdout", "向 stdout 输出单行机器可读 JSON"))

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			result.action = actionHelp
			return result, nil
		}
		return result, localizeFlagError(err, lang)
	}
	if readOnlyFlag && writableFlag {
		return result, fmt.Errorf("%s", tr(lang, "--read-only and --writable cannot be used together", "--read-only 与 --writable 不能同时使用"))
	}
	if cfg.TTL < time.Second || cfg.TTL > protocol.MaxTTLSeconds*time.Second {
		return result, fmt.Errorf("%s", tr(lang, "--ttl must be between 1 second and 2 hours", "--ttl 必须在 1 秒到 2 小时之间"))
	}
	shellFlag = strings.TrimSpace(shellFlag)
	if shellFlag != "" && fs.NArg() > 0 {
		return result, fmt.Errorf("%s", tr(lang,
			"--shell cannot be combined with a command; use one or the other",
			"--shell 不能和启动命令同时使用；二选一"))
	}

	cfg.Writable = !readOnlyFlag || writableFlag
	cfg.NoQR = noQRFlag
	cfg.JSON = jsonFlag
	if shellFlag != "" {
		cfg.Command = []string{shellFlag}
		cfg.NewSessionCommand = []string{shellFlag}
	} else {
		cfg.Command = append([]string(nil), fs.Args()...)
	}
	result.cfg = cfg
	return result, nil
}

func parseWaveArgs(args []string, getenv func(string) string, hostName string) (parsedArgs, error) {
	result := parsedArgs{commandName: "wave", mode: modeWaveShare, language: languageFromEnv(getenv)}
	if len(args) == 0 {
		return parseWaveShareArgs(result, nil, getenv, hostName)
	}
	switch args[0] {
	case "help", "-h", "--help":
		result.action = actionHelp
		return result, nil
	case "share", "host":
		result.commandName = "wave share"
		return parseWaveShareArgs(result, args[1:], getenv, hostName)
	case "join":
		result.commandName = "wave join"
		result.mode = modeWaveJoin
		return parseWaveJoinArgs(result, args[1:], getenv, hostName)
	}
	if strings.HasPrefix(args[0], "-") {
		return parseWaveShareArgs(result, args, getenv, hostName)
	}
	return result, fmt.Errorf(tr(result.language,
		"unknown wave subcommand %q; use share or join",
		"未知的 wave 子命令 %q；可用 share 或 join"), args[0])
}

func parseWaveShareArgs(result parsedArgs, args []string, getenv func(string) string, hostName string) (parsedArgs, error) {
	result.mode = modeWaveShare
	lang := result.language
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
		Writable:  true,
	}
	var (
		writableFlag bool
		readOnlyFlag bool
		noQRFlag     bool
		jsonFlag     bool
		excludes     = stringListValue{language: lang}
	)
	commandName := result.commandName
	if commandName == "" {
		commandName = "attach"
	}
	fs := flag.NewFlagSet("ttybeam "+commandName, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&cfg.RelayURL, "relay", cfg.RelayURL, tr(lang, "relay WebSocket URL", "中继 WebSocket 地址"))
	fs.Var(&ttlValue{target: &cfg.TTL, language: lang}, "ttl",
		tr(lang, "share lifetime (30m, 1800s, or seconds; max 2h)", "会话有效期（30m、1800s 或秒数，最大 2h）"))
	fs.StringVar(&cfg.Name, "name", cfg.Name, tr(lang, "host name shown by the relay", "中继里显示的主机名称"))
	fs.StringVar(&result.wave.WorkspaceID, "workspace", "",
		tr(lang, "Wave workspace ID; defaults to WAVETERM_WORKSPACEID", "Wave 工作区 ID；默认取 WAVETERM_WORKSPACEID"))
	fs.Var(&excludes, "exclude",
		tr(lang, "Wave pane ID to leave out; may be repeated", "不参与分享的 Wave 面板 ID；可以重复"))
	fs.Int64Var(&result.wave.SnapshotSize, "snapshot-size", 0,
		tr(lang, "initial replay limit per pane, in bytes", "每个面板的初始回放上限，单位字节"))
	fs.BoolVar(&readOnlyFlag, "read-only", false, tr(lang, "watch only; block remote input", "只看终端，不开放远程输入"))
	fs.BoolVar(&writableFlag, "writable", false, tr(lang, "allow remote control (default)", "允许远程操作工作区（默认）"))
	fs.BoolVar(&noQRFlag, "no-qr", false, tr(lang, "do not print a share QR code", "不显示分享链接二维码"))
	fs.BoolVar(&jsonFlag, "json", false, tr(lang, "print one machine-readable JSON line to stdout", "向 stdout 输出单行机器可读 JSON"))

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			result.action = actionHelp
			return result, nil
		}
		return result, localizeFlagError(err, lang)
	}
	if fs.NArg() != 0 {
		return result, fmt.Errorf("%s", tr(lang,
			"attach does not accept a command; it attaches terminals from the current host",
			"attach 不接受启动命令；它会接入当前主机里的终端"))
	}
	if readOnlyFlag && writableFlag {
		return result, fmt.Errorf("%s", tr(lang, "--read-only and --writable cannot be used together", "--read-only 与 --writable 不能同时使用"))
	}
	if cfg.TTL < time.Second || cfg.TTL > protocol.MaxTTLSeconds*time.Second {
		return result, fmt.Errorf("%s", tr(lang, "--ttl must be between 1 second and 2 hours", "--ttl 必须在 1 秒到 2 小时之间"))
	}
	if result.wave.SnapshotSize < 0 {
		return result, fmt.Errorf("%s", tr(lang, "--snapshot-size cannot be negative", "--snapshot-size 不能小于 0"))
	}

	cfg.Writable = !readOnlyFlag || writableFlag
	cfg.NoQR = noQRFlag
	cfg.JSON = jsonFlag
	result.cfg = cfg
	result.wave.Exclude = append([]string(nil), excludes.values...)
	return result, nil
}

func parseWaveJoinArgs(result parsedArgs, args []string, getenv func(string) string, hostName string) (parsedArgs, error) {
	result.join.Split = "right"
	lang := result.language
	positionals := make([]string, 0, 1)
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-h" || arg == "--help":
			result.action = actionHelp
			return result, nil
		case arg == "--split":
			if index+1 >= len(args) {
				return result, fmt.Errorf("%s", tr(lang,
					"--split needs a value: right, down, or tab",
					"--split 需要一个值：right、down 或 tab"))
			}
			index++
			result.join.Split = args[index]
		case strings.HasPrefix(arg, "--split="):
			result.join.Split = strings.TrimPrefix(arg, "--split=")
		case strings.HasPrefix(arg, "-"):
			return result, fmt.Errorf(tr(lang, "unknown option %q", "未知选项 %q"), arg)
		default:
			positionals = append(positionals, arg)
		}
	}
	if len(positionals) != 1 {
		return result, fmt.Errorf("%s", tr(lang,
			"usage: ttybeam wave join <full TTYBeam link> [--split right|down|tab]",
			"用法: ttybeam wave join <完整 TTYBeam 链接> [--split right|down|tab]"))
	}
	result.join.URL = strings.TrimSpace(positionals[0])
	if result.join.URL == "" {
		return result, fmt.Errorf("%s", tr(lang, "missing TTYBeam link", "缺少 TTYBeam 链接"))
	}
	return result, nil
}

type stringListValue struct {
	values   []string
	language string
}

func (v *stringListValue) String() string {
	if v == nil {
		return ""
	}
	return strings.Join(v.values, ",")
}

func (v *stringListValue) Set(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("%s", tr(v.language, "value cannot be empty", "值不能为空"))
	}
	v.values = append(v.values, value)
	return nil
}

type ttlValue struct {
	target   *time.Duration
	language string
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
		return fmt.Errorf("%s", tr(v.language, "TTL cannot be empty", "TTL 不能为空"))
	}
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
		if seconds <= 0 {
			return fmt.Errorf("%s", tr(v.language, "TTL must be greater than 0", "TTL 必须大于 0"))
		}
		*v.target = time.Duration(seconds) * time.Second
		return nil
	}
	duration, err := time.ParseDuration(value)
	if err != nil {
		return fmt.Errorf(tr(v.language, "cannot parse TTL %q", "无法解析 TTL %q"), value)
	}
	if duration <= 0 {
		return fmt.Errorf("%s", tr(v.language, "TTL must be greater than 0", "TTL 必须大于 0"))
	}
	*v.target = duration
	return nil
}

func usage(language string) string {
	lang := normalizeLanguage(language)
	if lang == "zh" {
		return fmt.Sprintf(`TTYBeam
在任何设备上接着用一组终端，不共享桌面。

用法:
  ttybeam [参数] [--] [命令 [参数...]]
  ttybeam share [flags] [--] [命令 [参数...]]
  ttybeam host  [flags] [--] [命令 [参数...]]   # share 的别名
  ttybeam attach [参数]             # 接入支持的终端软件里已打开的面板
  ttybeam wave join <链接> [--split right|down|tab]

默认启动 $SHELL，并打印一条可操作的工作区链接。拿到完整链接的人
可以操作这个工作区；只想让对方查看，加 --read-only。
分享过程中，Ctrl-C 会发给当前本地看到的终端。按 Ctrl-^ 可以重新显示链接。
按 Ctrl-\ 可以在主机上切换到浏览器新建的终端。按 Ctrl-_ 可以续期 30 分钟，最长不超过开始后的两小时。要结束这次分享，按 Ctrl-]。
普通分享里 Ctrl-C 不会结束分享。

Bash、Zsh、Fish 和任意终端程序都能用:
  ttybeam --shell bash
  ttybeam --shell zsh
  ttybeam --shell fish
  ttybeam share -- ssh build-box

attach 模式通过终端宿主提供的本地接口接入已有终端。目前支持
tmux，以及 Wave Terminal 0.14.5。在 tmux 里，请另开一个辅助面板
运行 attach，当前窗口里的其他面板会被分享。attach 期间，按 Ctrl-^
再次显示链接，按 Ctrl-_ 续期，按 Ctrl-] 停止。其他终端程序直接用
ttybeam 或 ttybeam share 新开一个共享终端。wave share 仍然可以用，
是兼容别名。

选项:
  --relay <url>     relay WebSocket 地址（默认环境变量 TTYBEAM_RELAY）
  --ttl <时长>      有效期，如 30m、1800s、45；默认 30m，最大 2h
  --name <名称>     relay 中显示的主机名称
  --shell <名称>    启动的 shell，例如 bash、zsh 或 fish
  --read-only       只看终端，不开放远程输入
  --writable        允许远程操作工作区（默认）
  --no-qr           不显示分享链接二维码
  --json            向 stdout 输出单行机器可读 JSON
  -h, --help        显示本帮助

attach 选项:
  --workspace <id>  指定 Wave 工作区；默认取 WAVETERM_WORKSPACEID
  --exclude <id>    排除一个 Wave 终端面板；可以重复
  --snapshot-size   每个终端的初始回放上限，单位字节

环境变量:
  TTYBEAM_RELAY     relay 地址
  TTYBEAM_VIEWER    viewer 站点，默认 %s

命令示例:
  ttybeam
  ttybeam --read-only
  ttybeam --shell zsh
  ttybeam share -- bash -l
  ttybeam attach
  ttybeam wave join 'https://ttybeam.pages.dev/t/<room>#k=...' --split right
`, protocol.DefaultViewerBase)
	}
	return fmt.Sprintf(`TTYBeam
Share a terminal workspace anywhere. No screen sharing.

Usage:
  ttybeam [flags] [--] [command [args...]]
  ttybeam share [flags] [--] [command [args...]]
  ttybeam host  [flags] [--] [command [args...]]   # alias for share
  ttybeam attach [flags]            # attach terminals already running in a supported host
  ttybeam wave join <link> [--split right|down|tab]

By default, TTYBeam starts $SHELL and prints a writable workspace link.
Anyone with the full link can control that workspace. Add --read-only to let
someone watch without input.
During a share, Ctrl-C goes to the terminal currently shown on the host.
Press Ctrl-^ to show the links again. Press Ctrl-\ to switch the host view
to a terminal created from the browser. Press Ctrl-_ to extend the share by
30 minutes, up to two hours from the start. Press Ctrl-] to end the share.
Ctrl-C does not end a normal share.

Any shell or terminal program works:
  ttybeam --shell bash
  ttybeam --shell zsh
  ttybeam --shell fish
  ttybeam share -- ssh build-box

attach mode uses the terminal host's local API. It supports tmux and
Wave Terminal 0.14.5. Inside tmux, run attach from a helper pane; the
other panes in the current window are shared. During attach, press
Ctrl-^ to show the links again, Ctrl-_ to extend the share, and Ctrl-]
to stop. Other terminal apps can use ttybeam or ttybeam share to start
a new shared shell. wave share remains available as a compatibility alias.

Options:
  --relay <url>       relay WebSocket URL (default: TTYBEAM_RELAY)
  --ttl <duration>    lifetime such as 30m, 1800s, or 45; default 30m, max 2h
  --name <name>       host name shown by the relay
  --shell <name>      shell to start, such as bash, zsh, or fish
  --read-only         watch only; block remote input
  --writable          allow remote control (default)
  --no-qr             do not print a share QR code
  --json              print one machine-readable JSON line to stdout
  -h, --help          show this help

Attach options:
  --workspace <id>    Wave workspace; defaults to WAVETERM_WORKSPACEID
  --exclude <id>      leave out a Wave pane; may be repeated
  --snapshot-size     initial replay limit per pane, in bytes

Environment:
  TTYBEAM_RELAY       relay URL
  TTYBEAM_VIEWER      viewer site; default %s

Examples:
  ttybeam
  ttybeam --read-only
  ttybeam --shell zsh
  ttybeam share -- bash -l
  ttybeam attach
  ttybeam wave join 'https://ttybeam.pages.dev/t/<room>#k=...' --split right
`, protocol.DefaultViewerBase)
}

func waveJoinUsage(language string) string {
	if normalizeLanguage(language) == "zh" {
		return `用法: ttybeam wave join <完整 TTYBeam 链接> [--split right|down|tab]

在当前 Wave 窗口打开查看页面板。--split 可用 right、down 或 tab。
`
	}
	return `Usage: ttybeam wave join <full TTYBeam link> [--split right|down|tab]

Open the viewer in the current Wave window. --split accepts right, down, or tab.
`
}

func languageFromEnv(getenv func(string) string) string {
	for _, key := range []string{"TTYBEAM_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := strings.TrimSpace(getenv(key)); value != "" {
			return normalizeLanguage(value)
		}
	}
	return "en"
}

func normalizeLanguage(value string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(value)), "zh") {
		return "zh"
	}
	return "en"
}

func tr(language, english, chinese string) string {
	if normalizeLanguage(language) == "zh" {
		return chinese
	}
	return english
}

func localizeFlagError(err error, language string) error {
	if err == nil || normalizeLanguage(language) != "zh" {
		return err
	}
	message := err.Error()
	if strings.HasPrefix(message, "invalid value ") {
		rest, ok := strings.CutPrefix(message, "invalid value ")
		if ok {
			value, flagPart, ok := strings.Cut(rest, " for flag -")
			if ok {
				flagName, detail, _ := strings.Cut(flagPart, ": ")
				return fmt.Errorf("参数 -%s 的取值无效：%s（%s）", flagName, value, detail)
			}
		}
	}
	for prefix, replacement := range map[string]string{
		"flag provided but not defined: ": "未知参数：",
		"flag needs an argument: ":        "参数缺少取值：",
		"bad flag syntax: ":               "参数格式不正确：",
	} {
		if rest, ok := strings.CutPrefix(message, prefix); ok {
			return fmt.Errorf("%s%s", replacement, rest)
		}
	}
	return err
}

func defaultHostName() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "unknown-host"
	} else {
		host = strings.TrimSuffix(host, ".local")
	}
	user := os.Getenv("USER")
	if user == "" {
		return host
	}
	return fmt.Sprintf("%s@%s", user, host)
}
