package main

import (
	"testing"

	tcell "github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/mode"
)

// As in Helix, "%" then "s" and a regex selects the matches as the regex
// is typed: every match a cursor of its own. Backspace follows the text;
// Esc gives the selection back; Enter keeps the result.
func TestSelectRegexPreview(t *testing.T) {
	a := newText("foo bar foo baz foo")
	typeKeys(a, "%s")
	typeKeys(a, "fo")
	require.Equal(t, 3, a.sel.Len(), "three matches shown before Enter")
	require.Equal(t, mode.Command, a.mode)

	typeKeys(a, "o bz")
	require.Equal(t, 1, a.sel.Len(), "no match for \"foo bz\": the selection as it was")
	for range 4 {
		key(a, tcell.KeyBackspace2)
	}
	require.Equal(t, 3, a.sel.Len(), "back to \"fo\"")

	key(a, tcell.KeyEsc)
	require.Equal(t, 1, a.sel.Len())
	require.Equal(t, 0, a.sel.Primary().From())
	require.Equal(t, 19, a.sel.Primary().To(), "the whole-file selection is back")

	typeKeys(a, "sbaz")
	key(a, tcell.KeyEnter)
	require.Equal(t, 1, a.sel.Len())
	require.Equal(t, "baz", string(a.buf.Slice(a.sel.Primary().From(), a.sel.Primary().To())))
	require.Equal(t, mode.Normal, a.mode)
}
