package main

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
)

// The table is the one source for keys and the palette, so a slip in it
// shows up everywhere: a repeated name or key silently hides a command.
func TestCommandTableIsConsistent(t *testing.T) {
	names, keys := map[string]bool{}, map[string]bool{}
	for _, c := range commands {
		require.NotEmpty(t, c.name)
		require.False(t, names[c.name], "name %s twice", c.name)
		names[c.name] = true
		if c.keys != "" {
			require.False(t, keys[c.keys], "key %s twice", c.keys)
			keys[c.keys] = true
		}
		// something must run it: a function, or a ':' line
		require.True(t, c.run != nil || c.typed != "", c.name)
	}

	// a two-key binding needs its first key bound as a prefix
	for k := range keys {
		if first, _, two := strings.Cut(k, " "); two {
			p, ok := bindings[first]
			require.True(t, ok, "%s has no prefix key %s", k, first)
			require.True(t, p.prefix, first)
		}
	}
}

// Every command a doc is written for is in the palette; prefixes aren't.
func TestPaletteListsDocumentedCommands(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	typeKeys(a, " ?")

	require.NotNil(t, a.picker)
	require.False(t, a.picker.HasPreview())
	var want int
	for _, c := range commands {
		if !c.prefix && c.doc != "" {
			want++
		}
	}
	require.Equal(t, want, a.picker.Total())
	for _, m := range a.picker.Matches() {
		require.NotContains(t, m.Text, "goto_prefix")
	}
}

// A line shows the name, the keys and the doc, so typing any of them finds
// the command.
func TestPaletteLineHasKeysAndDoc(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	typeKeys(a, " ?yank_to")
	m := a.picker.Matches()
	require.NotEmpty(t, m)
	require.Contains(t, m[0].Text, "yank_to_clipboard")
	require.Contains(t, m[0].Text, "space y")
	require.Contains(t, m[0].Text, "system clipboard")
}

// Enter runs the chosen command, here select_all, and closes the palette.
func TestPaletteRunsCommand(t *testing.T) {
	a := &App{buf: text.New([]byte("abc def"))}
	typeKeys(a, " ?select_all")
	pressKey(a, tcell.KeyEnter)

	require.Nil(t, a.picker)
	require.Equal(t, text.Range{Anchor: 0, Head: 7}, a.sel.Primary())
}

// The palette runs a command the same way its key does.
func TestPaletteMatchesKeys(t *testing.T) {
	for _, c := range commands {
		if c.run == nil || c.prefix || c.doc == "" || len(c.keys) != 1 {
			continue
		}
		// only plain one-key commands that act at once and need no prompt
		switch c.name {
		case "half_page_down", "half_page_up", "replace", "select_regex", "split_selection",
			"keep_selections", "remove_selections", "command_mode", "select_textobject_inner",
			"select_textobject_around":
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			viaKey := &App{buf: text.New([]byte("foo bar\nbaz qux")), height: 10}
			typeKeys(viaKey, "l"+c.keys)

			viaPalette := &App{buf: text.New([]byte("foo bar\nbaz qux")), height: 10}
			typeKeys(viaPalette, "l")
			c.run(viaPalette, 1)

			require.Equal(t, viaKey.buf.String(), viaPalette.buf.String())
			require.Equal(t, viaKey.sel, viaPalette.sel)
			require.Equal(t, viaKey.mode, viaPalette.mode)
		})
	}
}

// Typed commands: :quit from the palette quits; :open waits for a name in
// the command line.
func TestPaletteTypedCommands(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	typeKeys(a, " ?:quit")
	m := a.picker.Matches()
	require.NotEmpty(t, m)
	require.True(t, strings.HasPrefix(m[0].Text, ":quit"))
	require.True(t, a.pickerKey(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone)), "quits")

	a = &App{buf: text.New([]byte("abc"))}
	typeKeys(a, " ?:open")
	pressKey(a, tcell.KeyEnter)
	require.Equal(t, mode.Command, a.mode)
	require.Equal(t, "open ", a.cmdline)
}

// Esc closes the palette and nothing runs.
func TestPaletteEsc(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	typeKeys(a, " ?select_all")
	pressKey(a, tcell.KeyEsc)
	require.Nil(t, a.picker)
	require.Nil(t, a.hooks.onPick)
	require.Equal(t, text.Range{}, a.sel.Primary())
}

// The space menu is the table's space rows, e's text still live.
func TestSpaceMenuFromTable(t *testing.T) {
	a := &App{buf: text.New(nil)}
	var keys []string
	for _, r := range a.spaceMenu().Rows {
		keys = append(keys, r[0])
	}
	require.Equal(t, []string{"f", "F", "e", "E", "j", "y", "Y", "p", "P", "R", "c", "C", "/", "b", "g", "a", "r", "s", "S", "D", "k", "d", "?", "w"}, keys)
}
