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
		ReadOnlyURL: "https://ttybeam.pages.dev/t/room-token#k=out",
		TTL:         30 * time.Minute,
	}
	if err := Render(&out, info, Options{Color: false}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	rendered := out.String()
	for _, want := range []string{"TTYBEAM", "终端光束", "共享终端，不共享屏幕。", "只读链接", "30 分钟", info.ReadOnlyURL} {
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
		ReadOnlyURL: "https://ttybeam.pages.dev/t/room-token#k=out",
		WritableURL: "https://ttybeam.pages.dev/t/room-token#k=out&i=in",
		TTL:         time.Hour,
		Writable:    true,
	}
	if err := Render(&out, info, Options{Color: false, ShowQR: true, Width: 80}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	rendered := out.String()
	for _, want := range []string{"协作链接", "等同于把当前 shell 权限交给对方", "手机扫码", "█"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("render missing %q", want)
		}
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
		if got := FormatTTL(duration); got != want {
			t.Fatalf("FormatTTL(%s) = %q, want %q", duration, got, want)
		}
	}
}
