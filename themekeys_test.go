package main

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/config"
)

func themeApp(t *testing.T) *App {
	a := newText("x")
	a.cfg = config.Default()
	require.NoError(t, a.setTheme("ao"))
	return a
}

// :theme name switches; an unknown name is an error and keeps the theme.
func TestThemeCommand(t *testing.T) {
	a := themeApp(t)
	run(a, "theme catppuccin_mocha")
	require.Equal(t, "catppuccin_mocha", a.themeName)

	run(a, "theme nope")
	require.True(t, a.msg.err)
	require.Equal(t, "catppuccin_mocha", a.themeName)
}

// The picker applies the theme under the cursor as you move; Esc brings
// the old one back, Enter keeps the new one.
func TestThemePicker(t *testing.T) {
	a := themeApp(t)
	run(a, "theme")
	require.NotNil(t, a.picker)
	first := a.picker.Matches()[0].Text

	pressKey(a, tcell.KeyDown)
	second, _ := a.picker.Selected()
	require.Equal(t, second, a.themeName, "shown while moving")
	pressKey(a, tcell.KeyEsc)
	require.Equal(t, "ao", a.themeName, "cancelled")
	require.Nil(t, a.picker)

	run(a, "theme")
	typeKeys(a, "catppuccin_latte")
	pressKey(a, tcell.KeyEnter)
	require.Equal(t, "catppuccin_latte", a.themeName)
	_ = first
}

// Undercurl off flattens curly underlines to plain ones.
func TestUndercurlOff(t *testing.T) {
	a := themeApp(t)
	a.cfg.Editor.Undercurl = true
	require.NoError(t, a.setTheme("catppuccin_mocha"))
	curly := a.theme.Get("diagnostic.error").Underline

	a.cfg.Editor.Undercurl = false
	require.NoError(t, a.setTheme("catppuccin_mocha"))
	require.NotEqual(t, curly, a.theme.Get("diagnostic.error").Underline)
}
