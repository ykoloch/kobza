package main

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/config"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/picker"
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

// searchScreen is an App over files, with a screen whose events are
// collected, for the searches that answer from another goroutine.
func searchScreen(t *testing.T, files map[string]string) (*App, tcell.SimulationScreen, chan tcell.Event) {
	t.Helper()
	a := bufDir(t, files)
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
	return a, scr, events
}

// space / opens a picker at once and the query is typed in it, as in Helix:
// the list fills as files are read, Enter opens the match.
func TestGlobalSearchStreams(t *testing.T) {
	a, scr, events := searchScreen(t, map[string]string{"a.txt": "one needle\n", "b.txt": "none\n", "c.txt": "two\nneedle again\n"})

	a.globalSearch()
	require.NotNil(t, a.picker, "the list is open before anything is typed")
	require.Empty(t, a.picker.Matches())
	require.Equal(t, mode.Normal, a.mode, "no prompt on the command line")

	typeKeys(a, "needle")
	pumpUntil(t, scr, events, func() bool { return a.picker.Total() == 2 })
	sel, ok := a.picker.Selected()
	require.True(t, ok)
	require.Equal(t, "a.txt:1"+picker.ColSep+"one needle", sel)
	require.True(t, a.picker.HasPreview())
	require.Equal(t, "one needle", strings.Join(a.picker.Preview().Lines, "")[:10])

	pressKey(a, tcell.KeyEnter)
	require.Equal(t, 4, a.sel.Primary().Anchor)
	require.Equal(t, "a.txt", a.path)
}

// Every key is a new search: the results of the old query go, and an answer
// that was still on its way for it is not shown.
func TestGlobalSearchFollowsTheQuery(t *testing.T) {
	a, scr, events := searchScreen(t, map[string]string{"a.txt": "alpha\nbeta\n", "b.txt": "beta\ngamma\n"})
	a.globalSearch()

	typeKeys(a, "beta")
	pumpUntil(t, scr, events, func() bool { return a.picker.Total() == 2 })

	for range 4 {
		pressKey(a, tcell.KeyBackspace2)
	}
	require.Equal(t, 0, a.picker.Total(), "an empty query lists nothing")

	typeKeys(a, "gamma")
	pumpUntil(t, scr, events, func() bool { return a.picker.Total() == 1 })
	sel, _ := a.picker.Selected()
	require.Contains(t, sel, "b.txt:2")
	require.Equal(t, 1, a.picker.Total(), "nothing of beta is left")
}

// A query with no hits keeps the picker, so it can be typed on; Esc ends it.
func TestGlobalSearchNoMatchesStaysOpen(t *testing.T) {
	a, scr, events := searchScreen(t, map[string]string{"a.txt": "one\n"})
	a.globalSearch()
	typeKeys(a, "zzzz")
	pumpUntil(t, scr, events, func() bool { return a.msg.text == "0 matches" })
	require.NotNil(t, a.picker)

	pressKey(a, tcell.KeyEscape)
	require.Nil(t, a.picker)
}

// A regex that does not compile is said so in the footer; the picker stays,
// the rest of the query will make it one.
func TestGlobalSearchBadRegex(t *testing.T) {
	a, _, _ := searchScreen(t, map[string]string{"a.txt": "f(x)\n"})
	a.globalSearch()
	typeKeys(a, "f(")
	require.NotNil(t, a.picker)
	require.True(t, a.msg.err)
	require.Contains(t, a.msg.text, "invalid regex")
	require.Zero(t, a.picker.Total())
}
