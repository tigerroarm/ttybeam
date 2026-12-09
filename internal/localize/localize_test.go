package localize

import "testing"

func TestFromEnv(t *testing.T) {
	env := map[string]string{
		"TTYBEAM_LANG": "zh_CN.UTF-8",
		"LC_ALL":       "en_US.UTF-8",
	}
	if got := FromEnv(func(key string) string { return env[key] }); got != "zh" {
		t.Fatalf("FromEnv() = %q, want zh", got)
	}
	delete(env, "TTYBEAM_LANG")
	env["LC_ALL"] = ""
	env["LC_MESSAGES"] = "zh_CN.UTF-8"
	if got := FromEnv(func(key string) string { return env[key] }); got != "zh" {
		t.Fatalf("FromEnv() = %q, want zh", got)
	}
	if got := FromEnv(func(string) string { return "" }); got != "en" {
		t.Fatalf("FromEnv() = %q, want en", got)
	}
}

func TestText(t *testing.T) {
	if got := Text("zh_CN.UTF-8", "hello", "你好"); got != "你好" {
		t.Fatalf("Text() = %q", got)
	}
	if got := Text("fr_FR.UTF-8", "hello", "你好"); got != "hello" {
		t.Fatalf("Text() = %q", got)
	}
}
