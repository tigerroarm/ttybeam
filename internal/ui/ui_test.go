package ui

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestRenderChineseDashboard(t *testing.T) {
	var out bytes.Buffer
	info := SessionInfo{
		RoomID:      "room-token",
		HostName:    "difan 的 MacBook",
		Relay:       "wss://relay.example/ws",
		URL:         "https://ttybeam.pages.dev/t/room-token#k=out",
		ReadOnlyURL: "https://ttybeam.pages.dev/t/room-token#k=out",
		TTL:         30 * time.Minute,
	}
	if err := Render(&out, info, Options{Color: false, Language: "zh"}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	rendered := out.String()
	for _, want := range []string{"TTYBEAM", "不用安装查看端", "中继", "只读链接", "30 分钟", info.ReadOnlyURL} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("render missing %q:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, "\x1b[") {
		t.Fatal("color=false output contains ANSI escapes")
	}
	if strings.Contains(rendered, "协作链接") {
		t.Fatal("read-only render contains collaboration section")
	}
}

func TestWritableWarningAndQR(t *testing.T) {
	var out bytes.Buffer
	info := SessionInfo{
		RoomID:      "room-token",
		HostName:    "host",
		Relay:       "wss://relay.example/ws",
		URL:         "https://ttybeam.pages.dev/t/room-token#k=out&i=in",
		ReadOnlyURL: "https://ttybeam.pages.dev/t/room-token#k=out",
		WritableURL: "https://ttybeam.pages.dev/t/room-token#k=out&i=in",
		TTL:         time.Hour,
		Writable:    true,
	}
	if err := Render(&out, info, Options{Color: false, ShowQR: true, Width: 80, Language: "zh"}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	rendered := out.String()
	for _, want := range []string{"工作区链接 · 可操作", "只发给你信任的人", "只读链接 · 只给别人看时发这条", "可操作二维码", "\n  " + info.ReadOnlyURL + "\n", "█"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("render missing %q", want)
		}
	}
}

func TestRenderWaveReadOnlyDoesNotClaimControl(t *testing.T) {
	var out bytes.Buffer
	info := WaveInfo{
		RoomID:        "room",
		WorkspaceID:   "workspace-id",
		URL:           "https://viewer.example/t/room#k=out",
		ReadOnlyURL:   "https://viewer.example/t/room#k=out",
		TTL:           30 * time.Minute,
		SessionTitles: []string{"shell", "server"},
	}
	if err := RenderWave(&out, info, Options{Color: false, Language: "zh"}); err != nil {
		t.Fatalf("RenderWave: %v", err)
	}
	rendered := out.String()
	if !strings.Contains(rendered, "不能输入") {
		t.Fatalf("read-only Wave render is missing the permission warning:\n%s", rendered)
	}
	if strings.Contains(rendered, "拿到链接就能操作所有面板") {
		t.Fatalf("read-only Wave render claims remote control:\n%s", rendered)
	}
}

func TestFormatTTL(t *testing.T) {
	cases := map[time.Duration]string{
		30 * time.Minute:              "30 分钟",
		90 * time.Minute:              "1 小时 30 分钟",
		2 * time.Hour:                 "2 小时",
		45 * time.Second:              "45 秒",
		1*time.Minute + 5*time.Second: "1 分钟 5 秒",
	}
	for duration, want := range cases {
		if got := FormatTTLFor("zh", duration); got != want {
			t.Fatalf("FormatTTLFor(zh, %s) = %q, want %q", duration, got, want)
		}
	}
}

func TestRenderEnglishDashboard(t *testing.T) {
	var out bytes.Buffer
	info := SessionInfo{
		RoomID:      "room-token",
		HostName:    "host",
		Relay:       "wss://relay.example/ws",
		URL:         "https://viewer.example/t/room-token#k=out",
		ReadOnlyURL: "https://viewer.example/t/room-token#k=out",
		WritableURL: "https://viewer.example/t/room-token#k=out&i=in",
		TTL:         30 * time.Minute,
		Writable:    true,
	}
	if err := Render(&out, info, Options{Color: false, Language: "en_US.UTF-8"}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	rendered := out.String()
	for _, want := range []string{
		"Open the link",
		"Workspace link · writable",
		"Anyone with the full link",
		"30m",
		"remote control",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("English render missing %q:\n%s", want, rendered)
		}
	}
}

func TestRenderWaveEnglishReadOnly(t *testing.T) {
	var out bytes.Buffer
	info := WaveInfo{
		WorkspaceID:   "workspace-id",
		URL:           "https://viewer.example/t/room#k=out",
		ReadOnlyURL:   "https://viewer.example/t/room#k=out",
		TTL:           30 * time.Minute,
		SessionTitles: []string{"shell", "server"},
	}
	if err := RenderWave(&out, info, Options{Color: false, Language: "en"}); err != nil {
		t.Fatalf("RenderWave: %v", err)
	}
	rendered := out.String()
	for _, want := range []string{
		"Read-only link",
		"switch and watch, but no input",
		"Ctrl-]",
		"panes created by this share are removed",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("English Wave render missing %q:\n%s", want, rendered)
		}
	}
}

func TestRenderTmuxDashboardDoesNotMentionWave(t *testing.T) {
	var out bytes.Buffer
	info := WaveInfo{
		Kind:          "tmux",
		WorkspaceID:   "@3",
		URL:           "https://viewer.example/t/room#k=out",
		ReadOnlyURL:   "https://viewer.example/t/room#k=out",
		WritableURL:   "https://viewer.example/t/room#k=out&i=in",
		TTL:           30 * time.Minute,
		Writable:      true,
		SessionTitles: []string{"shell"},
	}
	if err := RenderWave(&out, info, Options{Color: false, Language: "en"}); err != nil {
		t.Fatalf("RenderWave: %v", err)
	}
	rendered := out.String()
	for _, want := range []string{"TTYBEAM × TMUX", "Ctrl-]", "Ctrl-^", "shared tmux panes keep running"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("tmux render missing %q:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, "WAVE") || strings.Contains(rendered, "wave join") {
		t.Fatalf("tmux render still talks about Wave:\n%s", rendered)
	}
}

func TestFormatTTLEnglish(t *testing.T) {
	cases := map[time.Duration]string{
		30 * time.Minute:              "30m",
		90 * time.Minute:              "1h 30m",
		2 * time.Hour:                 "2h",
		45 * time.Second:              "45s",
		1*time.Minute + 5*time.Second: "1m 5s",
	}
	for duration, want := range cases {
		if got := FormatTTLFor("en", duration); got != want {
			t.Fatalf("FormatTTLFor(en, %s) = %q, want %q", duration, got, want)
		}
	}
}

func TestSHQuoteProtectsWaveJoinURL(t *testing.T) {
	t.Parallel()

	link := "https://ttybeam.pages.dev/t/room#k=out&i=in"
	quoted := shQuote(link)
	if quoted != "'https://ttybeam.pages.dev/t/room#k=out&i=in'" {
		t.Fatalf("quoted link = %q", quoted)
	}
	if got := shQuote("a'b"); got != "'a'\\''b'" {
		t.Fatalf("quoted apostrophe = %q", got)
	}
}

func TestWindowTitleLanguage(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8")
	t.Setenv("TTYBEAM_LANG", "")
	var out bytes.Buffer
	SetWindowTitle(&out, 2, true)
	if got := out.String(); !strings.Contains(got, "writable") || !strings.Contains(got, "2 viewers") {
		t.Fatalf("English window title = %q", got)
	}

	out.Reset()
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	SetWindowTitle(&out, 2, true)
	if got := out.String(); !strings.Contains(got, "可操作") || !strings.Contains(got, "2 人连接") {
		t.Fatalf("Chinese window title = %q", got)
	}

	out.Reset()
	t.Setenv("TTYBEAM_LANG", "en")
	SetWindowTitle(&out, 2, false)
	if got := out.String(); !strings.Contains(got, "read-only") {
		t.Fatalf("language override did not win: %q", got)
	}
}
