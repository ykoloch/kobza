package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"
)

// Every name and alias the completion lists is a command runCommand
// knows, so the popup never offers what would fail.
func TestCompletionNamesAreCommands(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // config-open and config-reload read it
	for _, c := range typedCmds {
		for _, name := range append([]string{c.name}, c.aliases...) {
			a := bufDir(t, map[string]string{"f": "x"})
			a.cfg.Editor.Scrolloff = 5
			_ = a.setTheme("ao")
			run(a, name)
			require.NotContains(t, a.msg.text, "unknown command", name)
		}
	}
}

func texts(c completion) []string {
	var out []string
	for _, it := range c.items {
		out = append(out, it.text)
	}
	return out
}

// With no space typed the candidates are command names, matched fuzzily
// or by alias, the best first.
func TestCompleteCommandNames(t *testing.T) {
	a := themeApp(t)
	a.cmdline = ""
	require.Len(t, a.compute().items, len(typedCmds))

	a.cmdline = "rla"
	require.Equal(t, "reload-all", texts(a.compute())[0], "found by its alias")
	a.cmdline = "thm"
	require.Equal(t, []string{"theme"}, texts(a.compute()))
	a.cmdline = "zzz"
	require.Empty(t, a.compute().items)
}

// After a space the candidates are the command's arguments: themes,
// buffers or paths.
func TestCompleteArguments(t *testing.T) {
	a := themeApp(t)
	a.cmdline = "theme catppuccin_m"
	c := a.compute()
	require.Equal(t, "theme ", c.base)
	require.Contains(t, texts(c), "catppuccin_mocha")
	require.NotContains(t, texts(c), "ao")

	b := bufDir(t, map[string]string{"alpha.go": "a", "beta.go": "b"})
	require.NoError(t, os.Mkdir("sub", 0o755))
	require.NoError(t, os.WriteFile(filepath.Join("sub", "in.txt"), nil, 0o644))
	b.cmdline = "o "
	require.Equal(t, []string{"alpha.go", "beta.go", "sub/"}, texts(b.compute()))
	b.cmdline = "o sub/"
	require.Equal(t, []string{"sub/in.txt"}, texts(b.compute()))
	b.cmdline = "o AL"
	require.Equal(t, []string{"alpha.go"}, texts(b.compute()), "case ignored")

	run(b, "o alpha.go")
	run(b, "o beta.go")
	b.cmdline = "b al"
	require.Equal(t, []string{"alpha.go"}, texts(b.compute()))
}

// Tab walks the candidates and puts each in the line; Shift+Tab goes
// back; typing starts over from what was typed.
func TestCompleteTab(t *testing.T) {
	a := themeApp(t)
	typeKeys(a, ":rl")
	pressKey(a, tcell.KeyTab)
	first := a.cmdline
	pressKey(a, tcell.KeyTab)
	require.NotEqual(t, first, a.cmdline)
	pressKey(a, tcell.KeyBacktab)
	require.Equal(t, first, a.cmdline)

	typeKeys(a, "x")
	require.Nil(t, a.comp, "typing drops the list")
}

// A theme is shown while Tab walks the themes; Esc brings the old one
// back, Enter keeps the one in the line.
func TestCompleteThemePreview(t *testing.T) {
	a := themeApp(t)
	typeKeys(a, ":theme catppuccin_l")
	pressKey(a, tcell.KeyTab)
	require.Contains(t, a.themeName, "catppuccin_l")
	pressKey(a, tcell.KeyEsc)
	require.Equal(t, "ao", a.themeName)

	typeKeys(a, ":theme catppuccin_l")
	pressKey(a, tcell.KeyTab)
	chosen := a.themeName
	pressKey(a, tcell.KeyEnter)
	require.Equal(t, chosen, a.themeName)
}

// The popup shows only for ':' and is gone outside it.
func TestCompletionView(t *testing.T) {
	a := themeApp(t)
	require.Nil(t, a.completionView())
	typeKeys(a, ":the")
	v := a.completionView()
	require.NotNil(t, v)
	require.Equal(t, "theme", v.Items[0].Text)
	require.Equal(t, -1, v.Index)
	pressKey(a, tcell.KeyEsc)
	require.Nil(t, a.completionView())

	typeKeys(a, "/")
	require.Nil(t, a.completionView(), "a search prompt is not a command line")
}

// Tab to a theme and Enter keeps it: a later Esc in normal mode must not
// bring the old theme back.
func TestThemeKeptAfterEnterThenEsc(t *testing.T) {
	a := newText("x")
	require.NoError(t, a.setTheme("dracula"))
	typeKeys(a, ":theme onedar")
	a.complete(1)
	require.NotEqual(t, "dracula", a.themeName)
	chosen := a.themeName
	a.handleKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	a.handleKey(tcell.NewEventKey(tcell.KeyEsc, 0, 0))
	require.Equal(t, chosen, a.themeName)
}
