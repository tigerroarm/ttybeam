package cli

import (
	"strings"
	"testing"
	"time"
)

func TestParseDefaultWritableAndEnvironment(t *testing.T) {
	env := map[string]string{
		"TTYBEAM_RELAY":  "wss://relay.example/ws",
		"TTYBEAM_VIEWER": "https://viewer.example",
	}
	parsed, err := parseArgs(nil, func(key string) string { return env[key] }, "test-host")
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if !parsed.cfg.Writable {
		t.Fatal("default session must be writable")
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

func TestParseShellAppliesToNewTerminals(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish"} {
		parsed, err := parseArgs([]string{"--shell", shell}, func(string) string { return "" }, "host")
		if err != nil {
			t.Fatalf("parseArgs --shell %s: %v", shell, err)
		}
		if len(parsed.cfg.Command) != 1 || parsed.cfg.Command[0] != shell {
			t.Fatalf("command for --shell %s = %v", shell, parsed.cfg.Command)
		}
		if len(parsed.cfg.NewSessionCommand) != 1 || parsed.cfg.NewSessionCommand[0] != shell {
			t.Fatalf("new session command for --shell %s = %v", shell, parsed.cfg.NewSessionCommand)
		}
	}
}

func TestParseShellRejectsCommand(t *testing.T) {
	if _, err := parseArgs([]string{"--shell", "zsh", "--", "bash", "-l"}, func(string) string { return "" }, "host"); err == nil {
		t.Fatal("expected --shell with a command to fail")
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

func TestParseHostAliasIsWritable(t *testing.T) {
	parsed, err := parseArgs([]string{"host", "--", "bash"}, func(string) string { return "" }, "host")
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if !parsed.cfg.Writable {
		t.Fatal("host must default to writable")
	}
}

func TestParseReadOnly(t *testing.T) {
	parsed, err := parseArgs([]string{"--read-only"}, func(string) string { return "" }, "host")
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if parsed.cfg.Writable {
		t.Fatal("--read-only must disable writable mode")
	}
}

func TestParseTTLTooLong(t *testing.T) {
	if _, err := parseArgs([]string{"--ttl", "2h1m"}, func(string) string { return "" }, "host"); err == nil {
		t.Fatal("expected oversized ttl to fail")
	}
}

func TestParseWaveShare(t *testing.T) {
	parsed, err := parseArgs([]string{
		"wave", "share",
		"--workspace", "workspace-1",
		"--exclude", "bridge", "--exclude", "scratch",
		"--snapshot-size", "65536",
		"--read-only",
	}, func(string) string { return "" }, "host")
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if parsed.mode != modeWaveShare {
		t.Fatalf("mode = %v", parsed.mode)
	}
	if parsed.wave.WorkspaceID != "workspace-1" {
		t.Fatalf("wave config = %+v", parsed.wave)
	}
	if parsed.wave.SnapshotSize != 65536 {
		t.Fatalf("snapshot size = %d", parsed.wave.SnapshotSize)
	}
	if len(parsed.wave.Exclude) != 2 || parsed.wave.Exclude[1] != "scratch" {
		t.Fatalf("exclude = %v", parsed.wave.Exclude)
	}
	if parsed.cfg.Writable {
		t.Fatal("--read-only must disable writable mode")
	}
}

func TestParseAttach(t *testing.T) {
	parsed, err := parseArgs([]string{
		"attach",
		"--workspace", "workspace-1",
		"--read-only",
	}, func(string) string { return "" }, "host")
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if parsed.mode != modeWaveShare {
		t.Fatalf("mode = %v", parsed.mode)
	}
	if parsed.wave.WorkspaceID != "workspace-1" {
		t.Fatalf("attach config = %+v", parsed.wave)
	}
	if parsed.cfg.Writable {
		t.Fatal("--read-only must disable writable mode")
	}
}

func TestParseAttachRejectsShell(t *testing.T) {
	if _, err := parseArgs([]string{"attach", "--shell", "zsh"}, func(string) string { return "" }, "host"); err == nil {
		t.Fatal("expected attach --shell to fail")
	}
}

func TestParseWaveShareRejectsCommand(t *testing.T) {
	if _, err := parseArgs([]string{"wave", "share", "--", "zsh"}, func(string) string { return "" }, "host"); err == nil {
		t.Fatal("expected a Wave share command to be rejected")
	}
}

func TestParseWaveJoin(t *testing.T) {
	parsed, err := parseArgs([]string{
		"wave", "join", "https://viewer.example/t/room#k=secret", "--split", "down",
	}, func(string) string { return "" }, "host")
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if parsed.mode != modeWaveJoin {
		t.Fatalf("mode = %v", parsed.mode)
	}
	if parsed.join.Split != "down" || parsed.join.URL != "https://viewer.example/t/room#k=secret" {
		t.Fatalf("join config = %+v", parsed.join)
	}
}

func TestLanguageDefaultsToEnglish(t *testing.T) {
	parsed, err := parseArgs(nil, func(string) string { return "" }, "host")
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if parsed.language != "en" {
		t.Fatalf("language = %q, want en", parsed.language)
	}
	if help := usage(parsed.language); !strings.Contains(help, "Usage:") ||
		!strings.Contains(help, "ttybeam attach") ||
		!strings.Contains(help, "ttybeam wave join") ||
		!strings.Contains(help, "--shell") {
		t.Fatalf("English help is missing headings:\n%s", help)
	}
}

func TestLanguageFollowsChineseLocale(t *testing.T) {
	env := map[string]string{"LANG": "zh_CN.UTF-8"}
	parsed, err := parseArgs(nil, func(key string) string { return env[key] }, "host")
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if parsed.language != "zh" {
		t.Fatalf("language = %q, want zh", parsed.language)
	}
	if help := usage(parsed.language); !strings.Contains(help, "用法:") ||
		!strings.Contains(help, "ttybeam attach") ||
		!strings.Contains(help, "ttybeam wave join") ||
		!strings.Contains(help, "--shell") ||
		strings.Contains(help, "Your terminal workspace") {
		t.Fatalf("Chinese help is missing headings:\n%s", help)
	}
}

func TestLanguageOverride(t *testing.T) {
	env := map[string]string{"TTYBEAM_LANG": "zh", "LANG": "en_US.UTF-8"}
	parsed, err := parseArgs(nil, func(key string) string { return env[key] }, "host")
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if parsed.language != "zh" {
		t.Fatalf("language = %q, want zh override", parsed.language)
	}
}

func TestLocalizedFlagErrors(t *testing.T) {
	env := map[string]string{"LANG": "en_US.UTF-8"}
	if _, err := parseArgs([]string{"--read-only", "--writable"}, func(key string) string { return env[key] }, "host"); err == nil {
		t.Fatal("expected conflicting flags to fail")
	} else if !strings.Contains(err.Error(), "--read-only and --writable") {
		t.Fatalf("English error = %q", err)
	}

	env["LANG"] = "zh_CN.UTF-8"
	if _, err := parseArgs([]string{"--read-only", "--writable"}, func(key string) string { return env[key] }, "host"); err == nil {
		t.Fatal("expected conflicting flags to fail")
	} else if !strings.Contains(err.Error(), "--read-only 与 --writable") {
		t.Fatalf("Chinese error = %q", err)
	}

	if _, err := parseArgs([]string{"--ttl", "0"}, func(key string) string { return env[key] }, "host"); err == nil {
		t.Fatal("expected invalid TTL to fail")
	} else if !strings.Contains(err.Error(), "参数 -ttl 的取值无效") {
		t.Fatalf("Chinese flag error = %q", err)
	}
}
