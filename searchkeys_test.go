package main

import (
	"github.com/ykoloch/kobza/internal/config"
	"strings"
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
	require.Equal(t, "", a.prompt.label)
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

// A project search fills its list as files are read, and Enter opens the
// match; a search with no hits closes the list with a message.
func TestGlobalSearchStreams(t *testing.T) {
	a := bufDir(t, map[string]string{"a.txt": "one needle\n", "b.txt": "none\n", "c.txt": "two\nneedle again\n"})
	a.cfg = config.Default()
	scr := tcell.NewSimulationScreen("")
	require.NoError(t, scr.Init())
	scr.SetSize(80, 24)
	a.scr = scr
	events := make(chan tcell.Event, 100)
	go func() {
		for {
			ev := scr.PollEvent()
			if ev == nil {
				return
			}
			events <- ev
		}
	}()
	t.Cleanup(scr.Fini)

	a.globalSearch()
	typeKeys(a, "needle")
	pressKey(a, tcell.KeyEnter)
	require.NotNil(t, a.picker, "the list is open at once")
	pumpUntil(t, scr, events, func() bool { return a.picker.Total() == 2 })
	sel, ok := a.picker.Selected()
	require.True(t, ok)
	require.Contains(t, sel, "a.txt:1:5")
	require.True(t, a.picker.HasPreview())
	require.Equal(t, "one needle", strings.Join(a.picker.Preview().Lines, "")[:10])

	pressKey(a, tcell.KeyEnter)
	require.Equal(t, 4, a.sel.Primary().Anchor)

	a.globalSearch()
	typeKeys(a, "zzzz")
	pressKey(a, tcell.KeyEnter)
	pumpUntil(t, scr, events, func() bool { return a.picker == nil })
	require.True(t, a.msg.err)
}
