package cli

import (
	"testing"
	"time"
)

func TestParseDefaultReadOnlyAndEnvironment(t *testing.T) {
	env := map[string]string{
		"TTYBEAM_RELAY":  "wss://relay.example/ws",
		"TTYBEAM_VIEWER": "https://viewer.example",
	}
	parsed, err := parseArgs(nil, func(key string) string { return env[key] }, "test-host")
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if parsed.cfg.Writable {
		t.Fatal("default session is writable")
	}
	if parsed.cfg.TTL != 30*time.Minute {
		t.Fatalf("default ttl = %s", parsed.cfg.TTL)
	}
	if parsed.cfg.RelayURL != env["TTYBEAM_RELAY"] || parsed.cfg.ViewerURL != env["TTYBEAM_VIEWER"] {
		t.Fatalf("environment not applied: %+v", parsed.cfg)
	}
	if len(parsed.cfg.Command) != 0 {
		t.Fatalf("default command = %v", parsed.cfg.Command)
	}
}

func TestParseShareWritableCommand(t *testing.T) {
	parsed, err := parseArgs([]string{
		"share", "--writable", "--ttl", "45m", "--name", "工作站", "--no-qr", "--json", "--", "bash", "-l",
	}, func(string) string { return "" }, "test-host")
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if !parsed.cfg.Writable || !parsed.cfg.NoQR || !parsed.cfg.JSON {
		t.Fatalf("flags not applied: %+v", parsed.cfg)
	}
	if parsed.cfg.TTL != 45*time.Minute || parsed.cfg.Name != "工作站" {
		t.Fatalf("config = %+v", parsed.cfg)
	}
	if len(parsed.cfg.Command) != 2 || parsed.cfg.Command[0] != "bash" || parsed.cfg.Command[1] != "-l" {
		t.Fatalf("command = %v", parsed.cfg.Command)
	}
}

func TestParseTTLSeconds(t *testing.T) {
	parsed, err := parseArgs([]string{"--ttl", "90"}, func(string) string { return "" }, "host")
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if parsed.cfg.TTL != 90*time.Second {
		t.Fatalf("ttl = %s", parsed.cfg.TTL)
	}
}

func TestParseRejectsReadOnlyAndWritable(t *testing.T) {
	if _, err := parseArgs([]string{"--read-only", "--writable"}, func(string) string { return "" }, "host"); err == nil {
		t.Fatal("expected conflicting flags to fail")
	}
}

func TestParseDirectCommandAfterDoubleDash(t *testing.T) {
	parsed, err := parseArgs([]string{"--", "bash", "-lc", "echo hi"}, func(string) string { return "" }, "host")
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if len(parsed.cfg.Command) != 3 || parsed.cfg.Command[0] != "bash" {
		t.Fatalf("command = %v", parsed.cfg.Command)
	}
}

func TestParseHostAliasIsReadOnly(t *testing.T) {
	parsed, err := parseArgs([]string{"host", "--", "bash"}, func(string) string { return "" }, "host")
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if parsed.cfg.Writable {
		t.Fatal("host defaults to writable")
	}
}

func TestParseTTLTooLong(t *testing.T) {
	if _, err := parseArgs([]string{"--ttl", "2h1m"}, func(string) string { return "" }, "host"); err == nil {
		t.Fatal("expected oversized ttl to fail")
	}
}
