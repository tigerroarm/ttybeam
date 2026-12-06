package ui

import (
	"fmt"
	"io"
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
	ReadOnlyURL string
	WritableURL string
	TTL         time.Duration
	Viewers     int
	Writable    bool
}

type Options struct {
	Color  bool
	ShowQR bool
	Width  int
}

// Render lays out the pre-session dashboard. Callers must render this before
// putting the local terminal into raw mode.
func Render(w io.Writer, info SessionInfo, opts Options) error {
	var b strings.Builder

	fmt.Fprintln(&b)
	fmt.Fprintf(&b, "  %s\n", paint(opts.Color, green+bold, "━━━  TTYBEAM  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"))
	fmt.Fprintf(&b, "  %s\n\n", paint(opts.Color, blue, "共享终端，不共享屏幕。"))

	fmt.Fprintf(&b, "  %s  %s\n", paint(opts.Color, muted, "● 会话"), paint(opts.Color, green, "已加密上线"))
	fmt.Fprintf(&b, "  %s  %s\n", label(opts.Color, "房间"), info.RoomID)
	fmt.Fprintf(&b, "  %s  %s\n", label(opts.Color, "主机"), info.HostName)
	fmt.Fprintf(&b, "  %s  %s\n", label(opts.Color, "Relay"), info.Relay)
	fmt.Fprintf(&b, "  %s  %s   %s  %d 人   %s  %s\n\n",
		label(opts.Color, "有效期"),
		paint(opts.Color, orange, FormatTTL(info.TTL)),
		label(opts.Color, "观看"),
		info.Viewers,
		label(opts.Color, "输入"),
		inputMode(info, opts.Color),
	)

	fmt.Fprintf(&b, "  %s\n", paint(opts.Color, blue+bold, "只读链接"))
	fmt.Fprintf(&b, "  %s\n", paint(opts.Color, green, info.ReadOnlyURL))

	if info.Writable && info.WritableURL != "" {
		fmt.Fprintln(&b)
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, orange+bold, "⚠ 协作链接 · 可输入"))
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, orange, "可输入链接等同于把当前 shell 权限交给对方，只发给你信任的人。"))
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, orange, info.WritableURL))
	} else {
		fmt.Fprintln(&b)
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, muted, "当前为只读会话；需要远端输入时请重启并加 --writable。"))
	}

	if opts.ShowQR {
		fmt.Fprintln(&b)
		fmt.Fprintf(&b, "  %s\n", paint(opts.Color, muted, "手机扫码 · 只读进入"))
		if err := renderQR(&b, info.ReadOnlyURL); err != nil {
			fmt.Fprintf(&b, "  %s\n", paint(opts.Color, muted, "二维码生成失败，请直接复制上面的链接。"))
		}
	}

	fmt.Fprintln(&b)
	fmt.Fprintf(&b, "  %s\n", paint(opts.Color, muted, "本地结束分享：Ctrl-]  ·  或退出被分享的 shell"))

	fmt.Fprintln(&b)
	_, err := io.WriteString(w, b.String())
	return err
}

func RenderQR(w io.Writer, link string) error {
	return renderQR(w, link)
}

func SetWindowTitle(w io.Writer, viewers int, writable bool) {
	mode := "只读共享"
	if writable {
		mode = "协作中"
	}
	fmt.Fprintf(w, "\x1b]0;TTYBeam · %s · %d 人观看\x07", mode, viewers)
}

func RestoreWindowTitle(w io.Writer) {
	_, _ = io.WriteString(w, "\x1b]0;终端\x07")
}

func FormatTTL(d time.Duration) string {
	if d <= 0 {
		return "0 秒"
	}
	d = d.Round(time.Second)
	hours := int(d / time.Hour)
	minutes := int((d % time.Hour) / time.Minute)
	seconds := int((d % time.Minute) / time.Second)

	var parts []string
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

func inputMode(info SessionInfo, color bool) string {
	if info.Writable && info.WritableURL != "" {
		return paint(color, orange, "协作已开启")
	}
	return paint(color, green, "仅只读")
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
