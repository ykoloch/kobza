package main

import (
	"testing"

	tcell "github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/lsp"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
)

func key(a *App, k tcell.Key) { a.handleKey(tcell.NewEventKey(k, 0, 0)) }

// an insert-mode app with "fmt.Pr" typed and the popup open as a server's
// answer would open it
func popupApp(t *testing.T) *App {
	t.Helper()
	a := newText("fmt.Pr")
	a.mode = mode.Insert
	a.sel = cursorAt(6)
	a.lc = &lspCompletion{idx: -1}
	for _, l := range []string{"Println", "Printf", "Print", "Sprint"} {
		a.lc.all = append(a.lc.all, candidate{item: lsp.CompletionItem{Label: l, Text: l}, start: 4})
	}
	a.lc.all[1].extra = []byteEdit{{0, 0, "import \"fmt\"\n"}}
	a.refilterCompletion()
	return a
}

// the candidates are those the typed prefix matches, best first; typing
// narrows them, and a prefix nothing matches closes the popup
func TestCompletionFilter(t *testing.T) {
	a := popupApp(t)
	var got []string
	for _, c := range a.lc.shown {
		got = append(got, c.item.Label)
	}
	require.ElementsMatch(t, []string{"Println", "Printf", "Print"}, got)
	require.Equal(t, "Print", a.lc.shown[0].item.Label, "the shortest exact prefix first")

	typeKeys(a, "i")
	require.NotNil(t, a.lc)
	typeKeys(a, "z")
	require.Nil(t, a.lc, "nothing matches Priz")
}

// Tab shows the candidate in the text (a ghost), Esc takes it back out;
// the popup closes and so does insert
func TestCompletionPreviewAndEsc(t *testing.T) {
	a := popupApp(t)
	key(a, tcell.KeyTab)
	require.Equal(t, "fmt."+a.lc.shown[0].item.Label, a.buf.String())
	key(a, tcell.KeyTab)
	require.Equal(t, "fmt."+a.lc.shown[1].item.Label, a.buf.String(), "the next one replaces the first")
	key(a, tcell.KeyBacktab)
	key(a, tcell.KeyBacktab)
	require.Equal(t, "fmt."+a.lc.shown[len(a.lc.shown)-1].item.Label, a.buf.String(), "wraps to the last")

	key(a, tcell.KeyEsc)
	require.Equal(t, "fmt.Pr", a.buf.String())
	require.Equal(t, 6, a.sel.Primary().Head)
	require.Nil(t, a.lc)
	require.Equal(t, mode.Normal, a.mode, "one Esc: popup closed and insert left")
}

// Enter keeps the chosen candidate with the server's side edits, the
// cursor after the word; without a choice Enter is a newline
func TestCompletionAccept(t *testing.T) {
	a := popupApp(t)
	// Printf is the second best: choose it by name
	for a.lc.shown[max(a.lc.idx, 0)].item.Label != "Printf" || a.lc.idx < 0 {
		key(a, tcell.KeyTab)
	}
	key(a, tcell.KeyEnter)
	require.Equal(t, "import \"fmt\"\nfmt.Printf", a.buf.String())
	require.Equal(t, a.buf.Len(), a.sel.Primary().Head)
	require.Nil(t, a.lc)

	b := popupApp(t)
	key(b, tcell.KeyEnter)
	require.Equal(t, "fmt.Pr\n", b.buf.String(), "nothing chosen: a plain newline")
}

// typing after a choice keeps it: Tab to Println, then "(" goes after it
func TestCompletionTypeKeepsChoice(t *testing.T) {
	a := popupApp(t)
	key(a, tcell.KeyTab)
	chosen := a.lc.shown[0].item.Label
	typeKeys(a, "(")
	require.Equal(t, "fmt."+chosen+"()", a.buf.String())
	require.Nil(t, a.lc)
}

// the preview is one undo step with the typing around it, and ghosts
// leave nothing behind after Esc
func TestCompletionUndo(t *testing.T) {
	a := popupApp(t)
	a.checkpoint()
	a.insertSaved = true
	key(a, tcell.KeyTab)
	key(a, tcell.KeyEnter)
	key(a, tcell.KeyEsc)
	typeKeys(a, "u")
	require.Equal(t, "fmt.Pr", a.buf.String())
}

func TestCompletionNotInNormalMode(t *testing.T) {
	a := popupApp(t)
	a.mode = mode.Normal
	require.Nil(t, a.lcView())
	_ = text.Range{}
}

// An answer that comes after more word characters were typed is still
// good; one after other typing, or on another line, is not.
func TestStillAt(t *testing.T) {
	a := newText("x := s.Na")
	a.sel = cursorAt(9)
	before := []byte("x := s.")
	require.True(t, a.stillAt(0, before, 7), "typed Na since")
	a.sel = cursorAt(7)
	require.True(t, a.stillAt(0, before, 7), "nothing typed")
	a.sel = cursorAt(5)
	require.False(t, a.stillAt(0, before, 7), "moved back")
	b := newText("x := s.N(")
	b.sel = cursorAt(9)
	require.False(t, b.stillAt(0, before, 7), "a bracket typed since")
}
