// Package localize provides the small locale switch shared by user-facing
// command output. It intentionally supports only English and Simplified
// Chinese; every other locale falls back to English.
package localize

import (
	"os"
	"strings"
)

// Normalize returns "zh" for Chinese locale names and "en" for everything else.
func Normalize(value string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(value)), "zh") {
		return "zh"
	}
	return "en"
}

// FromEnv reads TTYBEAM_LANG first, then the standard Unix locale variables.
func FromEnv(getenv func(string) string) string {
	for _, key := range []string{"TTYBEAM_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := strings.TrimSpace(getenv(key)); value != "" {
			return Normalize(value)
		}
	}
	return "en"
}

// Detect is FromEnv using the process environment.
func Detect() string {
	return FromEnv(os.Getenv)
}

// Text selects one of the two supplied strings.
func Text(language, english, chinese string) string {
	if Normalize(language) == "zh" {
		return chinese
	}
	return english
}
