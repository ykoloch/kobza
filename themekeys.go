package main

import (
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/theme"
)

// themePicker lists the bundled themes; the one under the cursor is
// applied as you move, Enter keeps it, Esc brings the old one back.
func (a *App) themePicker() {
	old, oldName := a.theme, a.themeName
	restore := func() { a.theme, a.themeName = old, oldName }

	a.picker = picker.NewList(theme.Names())
	a.picker.SetCursor(a.themeName)
	a.onPick = func(name string) bool {
		if err := a.setTheme(name); err != nil {
			restore()
			a.msg = message{text: err.Error(), err: true}
		} else {
			a.rememberTheme()
		}
		return false
	}
	a.onPickMove = func(name string) {
		if a.setTheme(name) != nil {
			restore()
		}
	}
	a.onPickCancel = restore
}
