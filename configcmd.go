package main

import (
	"os"
	"path/filepath"

	"github.com/ykoloch/kobza/internal/config"
	"github.com/ykoloch/kobza/internal/view"
)

// openConfig is :config-open: the config file in a buffer of its own. A
// missing file is a new one, and its folder is made so that :w works.
func (a *App) openConfig() {
	p := config.Path()
	if p == "" {
		a.msg = message{text: "no config path: HOME is not set", err: true}
		return
	}
	if _, err := os.Stat(p); err != nil {
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
	}
	a.open(p)
}

// reloadConfig is :config-reload: read the config again and apply it. A
// broken file changes nothing and says why. Settings made with :set go
// with the old config; a language server already running keeps the
// settings it started with.
func (a *App) reloadConfig() {
	cfg, err := config.Load(config.Path())
	if err != nil {
		a.msg = message{text: err.Error(), err: true}
		return
	}
	old, oldTheme := a.cfg, a.themeName
	a.cfg = cfg
	view.ScrollOff = cfg.Editor.Scrolloff
	if err := a.setTheme(cfg.Theme); err != nil {
		a.cfg, a.cfgErr = old, err
		_ = a.setTheme(oldTheme)
		view.ScrollOff = old.Editor.Scrolloff
		a.msg = message{text: err.Error(), err: true}
		return
	}
	a.cfgErr = nil
	a.msg = message{text: "config reloaded"}
}
