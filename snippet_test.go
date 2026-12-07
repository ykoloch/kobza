package main

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/lsp"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
)

// An accepted snippet selects its first default; typing replaces it, Tab
// goes on to the next stop and the last one ends the snippet.
func TestSnippetTabstops(t *testing.T) {
	a := &App{buf: text.New([]byte("f(a ...any, b)")), mode: mode.Insert}
	a.startSnippet([]lsp.Stop{{Index: 1, Start: 2, End: 10}, {Index: 2, Start: 12, End: 13}, {Index: 0, Start: 14, End: 14}}, 0)
	require.Equal(t, text.Range{Anchor: 2, Head: 10}, a.sel.Primary(), "the first default is selected")

	typeKeys(a, "xy")
	require.Equal(t, "f(xy, b)", a.buf.String(), "typing replaced the default")
	pressKey(a, tcell.KeyTab)
	require.Equal(t, text.Range{Anchor: 6, Head: 7}, a.sel.Primary(), "the second default, moved with the edit")

	pressKey(a, tcell.KeyBacktab)
	require.Equal(t, 4, a.sel.Primary().Head, "back to the first, its end grown by what was typed")

	pressKey(a, tcell.KeyTab)
	pressKey(a, tcell.KeyTab)
	require.Nil(t, a.snip, "the last stop ends it")
	require.Equal(t, 8, a.sel.Primary().Head)
	pressKey(a, tcell.KeyTab)
	require.Equal(t, "f(xy, b)\t", a.buf.String(), "Tab is a tab again")
}

// A snippet with only $0 just puts the cursor there.
func TestSnippetCursorOnly(t *testing.T) {
	a := &App{buf: text.New([]byte("Println()")), mode: mode.Insert}
	a.startSnippet([]lsp.Stop{{Index: 0, Start: 8, End: 8}}, 0)
	require.Equal(t, text.Range{Anchor: 8, Head: 8}, a.sel.Primary())
	require.Nil(t, a.snip)
}

// Esc drops what is left of a snippet.
func TestSnippetEscape(t *testing.T) {
	a := &App{buf: text.New([]byte("f(a)")), mode: mode.Insert}
	a.startSnippet([]lsp.Stop{{Index: 1, Start: 2, End: 3}, {Index: 0, Start: 4, End: 4}}, 0)
	pressKey(a, tcell.KeyEsc)
	require.Nil(t, a.snip)
}
