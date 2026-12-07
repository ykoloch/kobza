package main

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

func newText(s string) *App { return &App{buf: text.New([]byte(s))} }

// /foo Enter selects the next match after the cursor; n and N walk the
// matches, wrapping round.
func TestSearchNextPrev(t *testing.T) {
	a := newText("foo bar foo baz foo")
	typeKeys(a, "/foo")
	pressKey(a, tcell.KeyEnter)
	require.Equal(t, text.Range{Anchor: 8, Head: 11}, a.sel.Primary(), "the cursor sat on the first foo: the next one")

	typeKeys(a, "n")
	require.Equal(t, 16, a.sel.Primary().Anchor)
	typeKeys(a, "n")
	require.Equal(t, 0, a.sel.Primary().Anchor, "wrapped")
	typeKeys(a, "N")
	require.Equal(t, 16, a.sel.Primary().Anchor, "back, wrapped")
	typeKeys(a, "N")
	require.Equal(t, 8, a.sel.Primary().Anchor)
}

// ? goes backwards from the cursor.
func TestSearchBackwards(t *testing.T) {
	a := newText("ab ab ab")
	typeKeys(a, "gl?ab")
	pressKey(a, tcell.KeyEnter)
	require.Equal(t, 6, a.sel.Primary().Anchor)
}

// Without a pattern or a match, n says so and leaves the selection.
func TestSearchNothing(t *testing.T) {
	a := newText("abc")
	typeKeys(a, "n")
	require.True(t, a.msg.err)

	typeKeys(a, "/zzz")
	pressKey(a, tcell.KeyEnter)
	require.True(t, a.msg.err)
	require.Equal(t, 0, a.sel.Primary().Anchor)
}

// A bad regex is an error message, not a crash; Esc cancels the prompt.
func TestSearchBadRegex(t *testing.T) {
	a := newText("abc")
	typeKeys(a, "/(")
	pressKey(a, tcell.KeyEnter)
	require.True(t, a.msg.err)
	typeKeys(a, "/x")
	pressKey(a, tcell.KeyEsc)
	require.Equal(t, "", a.prompt)
}

// * searches for the selected word (whole words only); n finds the next.
func TestSearchSelection(t *testing.T) {
	a := newText("cat concat cat")
	typeKeys(a, "w") // selects "cat "
	typeKeys(a, "*")
	require.Contains(t, a.msg.text, "search:")
	typeKeys(a, "n")
	require.Equal(t, 11, a.sel.Primary().Anchor, "concat is not a whole-word match")
}

// In Select mode a search extends the selection to the match.
func TestSearchExtends(t *testing.T) {
	a := newText("one two three")
	typeKeys(a, "v/thr")
	pressKey(a, tcell.KeyEnter)
	require.Equal(t, text.Range{Anchor: 0, Head: 11}, a.sel.Primary())
}
