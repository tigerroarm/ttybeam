package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

const (
	reset  = "\x1b[0m"
	green  = "\x1b[38;2;124;255;178m"
	blue   = "\x1b[38;2;100;216;255m"
	orange = "\x1b[38;2;255;184;107m"
	muted  = "\x1b[38;2;130;140;150m"
	bold   = "\x1b[1m"
)

type SessionInfo struct {
	RoomID      string
	HostName    string
	Relay       string
	URL         string
	ReadOnlyURL string
	WritableURL string
	TTL         time.Duration
	Viewers     int
	Writable    bool
}

type Options struct {
	Color    bool
	ShowQR   bool
	Width    int
	Language string
}

type WaveInfo struct {
	Kind          string
	RoomID        string
	HostName      string
	WorkspaceID   string
	Relay         string
	URL           string
	ReadOnlyURL   string
	WritableURL   string
	TTL           time.Duration
	Viewers       int
	Writable      bool
	SessionTitles []string
}

// Render lays out the pre-session dashboard. Callers must render this before
// putting the local terminal into raw mode.
func Render(w io.Writer, info SessionInfo, opts Options) error {
	lang := languageFor(opts)
	var b strings.Builder

	fmt.Fprintln(&b)
	fmt.Fprintf(&b, "  %s\n", paint(opts.Color, green+bold, "━━━  TTYBEAM  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"))
	fmt.Fprintf(&b, "  %s\n\n", paint(opts.Color, blue, tr(lang,
		"Open the link in a browser on any device. No viewer app or login needed.",
		"换台电脑或手机，用浏览器打开链接就能继续使用。不用安装查看端，也不用登录。")))

	fmt.Fprintf(&b, "  %s  %s\n",
		paint(opts.Color, muted, "● "+tr(lang, "session", "会话")),
		paint(opts.Color, green, tr(lang, "encrypted and online", "已加密上线")))

	if info.Writable && info.WritableURL != "" {
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, orange+bold,
			tr(lang, "Workspace link · writable", "工作区链接 · 可操作")))
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, orange, info.WritableURL))
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, muted,
			tr(lang,
				"Anyone with the full link can control the terminal. Send it only to people you trust.",
				"拿到完整链接就能操作终端。只发给你信任的人。")))
		renderReadOnlyAlternative(&b, info.ReadOnlyURL, info.WritableURL, opts.Color, lang)
	} else {
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, blue+bold, tr(lang, "Read-only link", "只读链接")))
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, green, info.URL))
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, muted,
			tr(lang,
				"This link can only watch. To allow remote control, restart without --read-only.",
				"当前链接只能看；需要远程操作时，重启并去掉 --read-only。")))
	}

	if opts.ShowQR {
		fmt.Fprintln(&b)
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, muted, qrLabel("workspace", info.Writable && info.WritableURL != "", lang)))
		if err := renderQR(&b, info.URL); err != nil {
			fmt.Fprintf(&b, "  %s\n", paint(opts.Color, muted,
				tr(lang, "Could not draw the QR code. Copy the link above.", "二维码生成失败，请直接复制上面的链接。")))
		}
	}

	fmt.Fprintln(&b)
	fmt.Fprintf(&b, "  %s  %s\n", label(opts.Color, tr(lang, "Room", "房间")), info.RoomID)
	fmt.Fprintf(&b, "  %s  %s\n", label(opts.Color, tr(lang, "Host", "主机")), info.HostName)
	fmt.Fprintf(&b, "  %s  %s\n", label(opts.Color, tr(lang, "Relay", "中继")), info.Relay)
	fmt.Fprintf(&b, "  %s  %s   %s  %d %s   %s  %s\n\n",
		label(opts.Color, tr(lang, "Expires", "有效期")),
		paint(opts.Color, orange, FormatTTLFor(lang, info.TTL)),
		label(opts.Color, tr(lang, "Viewers", "观看")),
		info.Viewers,
		tr(lang, "viewers", "人"),
		label(opts.Color, tr(lang, "Input", "输入")),
		inputMode(info, opts.Color, lang),
	)
	fmt.Fprintf(&b, "  %s\n", paint(opts.Color, muted,
		tr(lang,
			"Show links: Ctrl-^ · Switch terminal: Ctrl-\\ · Extend 30m: Ctrl-_ · End locally: Ctrl-] · exiting the first shell ends the share only if no other terminal is open",
			"重新显示链接：Ctrl-^  ·  切换终端：Ctrl-\\  ·  续期 30 分钟：Ctrl-_  ·  本地结束分享：Ctrl-]  ·  只有没有其他终端时，退出第一个 shell 才会结束分享")))

	fmt.Fprintln(&b)
	_, err := io.WriteString(w, b.String())
	return err
}

func RenderQR(w io.Writer, link string) error {
	return renderQR(w, link)
}

func RenderWave(w io.Writer, info WaveInfo, opts Options) error {
	lang := languageFor(opts)
	var b strings.Builder
	link := info.ReadOnlyURL
	labelText := tr(lang, "Read-only link", "只读链接")
	if info.Writable {
		link = info.WritableURL
		labelText = tr(lang, "Writable link", "可操作链接")
	}

	tmux := info.Kind == "tmux"
	banner := "━━━  TTYBEAM × WAVE  ━━━━━━━━━━━━━━━━━━━━━"
	intro := tr(lang,
		"Bring the terminals already running in Wave to another device or another Wave window.",
		"把 Wave 里正在跑的终端，带到另一台设备或另一个 Wave。")
	sourceLabel := "Wave"
	if tmux {
		banner = "━━━  TTYBEAM × TMUX  ━━━━━━━━━━━━━━━━━━━━━"
		intro = tr(lang,
			"Share the other panes in this tmux window with another device.",
			"把这个 tmux 窗口里的其他面板分享到另一台设备。")
		sourceLabel = "tmux"
	}

	fmt.Fprintln(&b)
	fmt.Fprintf(&b, "  %s\n", paint(opts.Color, green+bold, banner))
	fmt.Fprintf(&b, "  %s\n\n", paint(opts.Color, blue, intro))

	fmt.Fprintf(&b, "  %s  %s\n",
		paint(opts.Color, muted, "● "+tr(lang, "online", "已上线")),
		paint(opts.Color, green, tr(lang, "encrypted relay · no desktop sharing", "加密中转，不共享桌面")))
	fmt.Fprintf(&b, "  %s  %s\n", label(opts.Color, sourceLabel), shortID(info.WorkspaceID))
	fmt.Fprintf(&b, "  %s  %s\n", label(opts.Color, tr(lang, "Host", "主机")), info.HostName)
	fmt.Fprintf(&b, "  %s  %d  %s\n",
		label(opts.Color, tr(lang, "Terminals", "终端")),
		len(info.SessionTitles),
		strings.Join(info.SessionTitles, " · "))
	fmt.Fprintf(&b, "  %s  %s   %s  %d %s\n\n",
		label(opts.Color, tr(lang, "Expires", "有效期")),
		paint(opts.Color, orange, FormatTTLFor(lang, info.TTL)),
		label(opts.Color, tr(lang, "Viewers", "观看")),
		info.Viewers,
		tr(lang, "viewers", "人"),
	)

	if info.Writable {
		fmt.Fprintf(&b, "  %s · %s\n", paint(opts.Color, muted, labelText),
			paint(opts.Color, orange,
				tr(lang, "anyone with the link can control every pane", "拿到链接就能操作所有面板")))
	} else {
		fmt.Fprintf(&b, "  %s · %s\n", paint(opts.Color, muted, labelText),
			paint(opts.Color, green,
				tr(lang, "switch and watch, but no input", "可以切换和查看，不能输入")))
	}
	fmt.Fprintf(&b, "  %s\n", paint(opts.Color, orange, link))
	if info.Writable {
		renderReadOnlyAlternative(&b, info.ReadOnlyURL, link, opts.Color, lang)
	}
	fmt.Fprintln(&b)
	if tmux {
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, muted,
			tr(lang, "Open the link in a browser on the other device.", "在另一台设备的浏览器里打开链接。")))
	} else {
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, muted,
			tr(lang, "Open it in Wave on another device:", "在另一台设备的 Wave 里运行：")))
		fmt.Fprintf(&b, "  ttybeam wave join %s\n", paint(opts.Color, green, shQuote(link)))
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, muted,
			tr(lang,
				"Or open the link in any device’s browser, without installing Wave.",
				"也可以在任意设备的浏览器打开链接，不用安装 Wave。")))
	}

	if opts.ShowQR {
		fmt.Fprintln(&b)
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, muted, qrLabel("pane", info.Writable, lang)))
		if err := renderQR(&b, link); err != nil {
			fmt.Fprintf(&b, "  %s\n", paint(opts.Color, muted,
				tr(lang, "Could not draw the QR code. Copy the link above.", "二维码生成失败，请复制上面的链接。")))
		}
	}

	fmt.Fprintln(&b)
	stopText := tr(lang,
		"Press Ctrl-] to stop sharing, or Ctrl-^ to show the links again. Existing Wave terminals keep running; panes created by this share are removed.",
		"按 Ctrl-] 停止分享，或按 Ctrl-^ 再次显示链接。Wave 原有的终端会继续运行，这次分享创建的面板会被删除。")
	if tmux {
		stopText = tr(lang,
			"Press Ctrl-] to stop sharing, or Ctrl-^ to show the links again. The shared tmux panes keep running.",
			"按 Ctrl-] 停止分享，或按 Ctrl-^ 再次显示链接。已分享的 tmux 面板会继续运行。")
	}
	fmt.Fprintf(&b, "  %s\n", paint(opts.Color, muted, stopText))
	fmt.Fprintln(&b)
	_, err := io.WriteString(w, b.String())
	return err
}

func renderReadOnlyAlternative(w io.Writer, readOnly, writable string, color bool, lang string) {
	if readOnly == "" || readOnly == writable {
		return
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "  %s\n", paint(color, blue+bold,
		tr(lang, "Read-only link · share this when others only need to watch", "只读链接 · 只给别人看时发这条")))
	fmt.Fprintf(w, "  %s\n", paint(color, green, readOnly))
}

func qrLabel(target string, writable bool, lang string) string {
	if writable {
		return tr(lang, "Scan on your phone · writable QR, same as the control link", "手机扫码 · 可操作二维码，权限与控制链接相同")
	}
	if target == "pane" {
		return tr(lang, "Scan on your phone · read-only pane", "手机扫码 · 只读面板")
	}
	return tr(lang, "Scan on your phone · read-only workspace", "手机扫码 · 只读工作区")
}

func shortID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}

func shQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func SetWindowTitle(w io.Writer, viewers int, writable bool) {
	lang := DetectLanguage()
	mode := tr(lang, "read-only", "只读")
	if writable {
		mode = tr(lang, "writable", "可操作")
	}
	if lang == "en" {
		fmt.Fprintf(w, "\x1b]0;TTYBeam · %s · %d viewers\x07", mode, viewers)
		return
	}
	fmt.Fprintf(w, "\x1b]0;TTYBeam · %s · %d 人连接\x07", mode, viewers)
}

func RestoreWindowTitle(w io.Writer) {
	title := tr(DetectLanguage(), "Terminal", "终端")
	fmt.Fprintf(w, "\x1b]0;%s\x07", title)
}

func FormatTTL(d time.Duration) string {
	return FormatTTLFor(DetectLanguage(), d)
}

func FormatTTLFor(language string, d time.Duration) string {
	lang := normalizeLanguage(language)
	if d <= 0 {
		return tr(lang, "0s", "0 秒")
	}
	d = d.Round(time.Second)
	hours := int(d / time.Hour)
	minutes := int((d % time.Hour) / time.Minute)
	seconds := int((d % time.Minute) / time.Second)

	var parts []string
	if lang == "en" {
		if hours > 0 {
			parts = append(parts, fmt.Sprintf("%dh", hours))
		}
		if minutes > 0 {
			parts = append(parts, fmt.Sprintf("%dm", minutes))
		}
		if seconds > 0 && hours == 0 {
			parts = append(parts, fmt.Sprintf("%ds", seconds))
		}
		if len(parts) == 0 {
			return "0s"
		}
		return strings.Join(parts, " ")
	}
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%d 小时", hours))
	}
	if minutes > 0 {
		parts = append(parts, fmt.Sprintf("%d 分钟", minutes))
	}
	if seconds > 0 && hours == 0 {
		parts = append(parts, fmt.Sprintf("%d 秒", seconds))
	}
	if len(parts) == 0 {
		return "0 秒"
	}
	return strings.Join(parts, " ")
}

func inputMode(info SessionInfo, color bool, language string) string {
	if info.Writable && info.WritableURL != "" {
		return paint(color, orange, tr(language, "remote control", "远程可操作"))
	}
	return paint(color, green, tr(language, "watch only", "仅只读"))
}

func languageFor(opts Options) string {
	if strings.TrimSpace(opts.Language) != "" {
		return normalizeLanguage(opts.Language)
	}
	return DetectLanguage()
}

// DetectLanguage uses the Unix locale variables and defaults to English.
func DetectLanguage() string {
	for _, key := range []string{"TTYBEAM_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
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

func label(color bool, text string) string {
	padded := text + strings.Repeat(" ", max(0, 6-displayWidth(text)))
	return paint(color, muted, padded)
}

func paint(enabled bool, style, text string) string {
	if !enabled {
		return text
	}
	return style + text + reset
}

func displayWidth(s string) int {
	width := 0
	for _, r := range s {
		if r >= 0x2e80 {
			width += 2
		} else {
			width++
		}
	}
	return width
}

func renderQR(w io.Writer, link string) error {
	code, err := qrcode.New(link, qrcode.Low)
	if err != nil {
		return err
	}
	code.DisableBorder = true
	bitmap := code.Bitmap()

	const quietZone = 4
	size := len(bitmap) + quietZone*2
	grid := make([][]bool, size)
	for i := range grid {
		grid[i] = make([]bool, size)
	}
	for y, row := range bitmap {
		copy(grid[y+quietZone][quietZone:], row)
	}

	const qrStyle = "\x1b[30;47m"
	var b strings.Builder
	for y := 0; y < size; y += 2 {
		b.WriteString("  ")
		b.WriteString(qrStyle)
		for x := 0; x < size; x++ {
			top := grid[y][x]
			bottom := false
			if y+1 < size {
				bottom = grid[y+1][x]
			}
			switch {
			case top && bottom:
				b.WriteRune('█')
			case top:
				b.WriteRune('▀')
			case bottom:
				b.WriteRune('▄')
			default:
				b.WriteByte(' ')
			}
		}
		b.WriteString(reset)
		b.WriteByte('\n')
	}
	_, err = io.WriteString(w, b.String())
	return err
}
