package main

import (
	"os"
	"path/filepath"
	"strings"
)

// themeStatePath is the file remembering the theme chosen with :theme, so
// it outlives the session without the editor rewriting the user's config.
func themeStatePath() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "kobza", "theme")
}

// savedThemeName is the theme chosen last time, "" if none.
func savedThemeName() string {
	p := themeStatePath()
	if p == "" {
		return ""
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// rememberTheme stores the current theme's name for the next start;
// best effort, a read-only home is no reason to bother the user.
func (a *App) rememberTheme() {
	p := themeStatePath()
	if p == "" {
		return
	}
	if os.MkdirAll(filepath.Dir(p), 0o755) == nil {
		_ = os.WriteFile(p, []byte(a.themeName+"\n"), 0o644)
	}
}
