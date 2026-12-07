package render

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/layout"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/view"
)

// cols reads columns [from, to) of row y.
func cols(_ tcell.Screen, get func(x, y int) rune, from, to, y int) string {
	var sb strings.Builder
	for x := from; x < to; x++ {
		sb.WriteRune(get(x, y))
	}
	return sb.String()
}

// two windows side by side on a 41-column screen: 20 columns, a separator
// column, 20 columns; the active window is the right one.
func sideBySide(t *testing.T) (scr tcell.SimulationScreen, get func(x, y int) rune) {
	t.Helper()
	s := newScreen(t, 41, 8)
	tr := layout.New()
	tr.Split(1, layout.SideBySide)
	other := Pane{
		Buf:    text.New([]byte("alpha\nbeta")),
		Sel:    at(0),
		Status: Status{Path: "a.txt"},
	}
	Draw(s, text.New([]byte("gamma")), 0, at(1), mode.Normal, ao, Status{
		Path:    "b.txt",
		Windows: &Windows{Tree: tr, Active: 2, Others: map[int]Pane{1: other}},
	})
	return s, func(x, y int) rune { return runeAt(s, x, y) }
}

// Each window gets its share of the row: the text of both is there, each
// after its own gutter, with a line between them.
func TestDrawWindowsSideBySide(t *testing.T) {
	scr, get := sideBySide(t)
	require.Equal(t, "alpha", cols(scr, get, 3, 8, 0))
	require.Equal(t, "beta", cols(scr, get, 3, 7, 1))
	require.Equal(t, "gamma", cols(scr, get, 21+3, 21+8, 0))
	for y := range 9 {
		require.Equal(t, '│', get(20, y), "separator on row %d", y)
	}
	require.Equal(t, '1', get(1, 0), "the left gutter")
	require.Equal(t, '1', get(22, 0), "the right gutter starts at its own corner")
}

// Each window has its own statusline on the row under its text; only the
// window with the cursor has the mode chip.
func TestDrawWindowsEachHasAStatusline(t *testing.T) {
	scr, get := sideBySide(t)
	left := cols(scr, get, 0, 20, 8)
	right := cols(scr, get, 21, 41, 8)
	require.Contains(t, left, "a.txt")
	require.NotContains(t, left, "NOR")
	require.Contains(t, right, "b.txt")
	require.Contains(t, right, "NOR")
}

// Only the window with the cursor draws it, and in its own column range.
func TestDrawWindowsOneCursor(t *testing.T) {
	scr, _ := sideBySide(t)
	x, y, _ := cursorCell(t, scr)
	require.Equal(t, [2]int{21 + textCol + 1, 0}, [2]int{x, y})
}

// Stacked windows share the height; each statusline closes its window.
func TestDrawWindowsStacked(t *testing.T) {
	s := newScreen(t, 30, 8) // 10 rows: 9 for windows, 5 and 4
	tr := layout.New()
	tr.Split(1, layout.Stacked)
	other := Pane{Buf: text.New([]byte("top")), Sel: at(0), Status: Status{Path: "a.txt"}}
	Draw(s, text.New([]byte("bottom")), 0, at(0), mode.Normal, ao, Status{
		Path:    "b.txt",
		Windows: &Windows{Tree: tr, Active: 2, Others: map[int]Pane{1: other}},
	})
	get := func(x, y int) rune { return runeAt(s, x, y) }
	require.Equal(t, "top", cols(s, get, 3, 6, 0))
	require.Contains(t, cols(s, get, 0, 30, 4), "a.txt", "the top window's statusline")
	require.Equal(t, "bottom", cols(s, get, 3, 9, 5))
	require.Contains(t, cols(s, get, 0, 30, 8), "b.txt")
	require.Contains(t, cols(s, get, 0, 30, 8), "NOR")
}

// A single-window layout draws exactly like no layout at all.
func TestDrawOneWindowLayoutIsPlain(t *testing.T) {
	plain := newScreen(t, 30, 4)
	Draw(plain, text.New([]byte("abc")), 0, at(1), mode.Normal, ao, Status{Path: "a.txt"})
	laid := newScreen(t, 30, 4)
	Draw(laid, text.New([]byte("abc")), 0, at(1), mode.Normal, ao, Status{Path: "a.txt", Windows: &Windows{Tree: layout.New(), Active: 1}})
	for y := range 6 {
		require.Equal(t, rowText(plain, y), rowText(laid, y))
	}
}

// Area is what the windows share: one row less under the bufferline, and
// the tree's columns and its line off the left.
func TestArea(t *testing.T) {
	scr := newScreen(t, 60, 5) // 60 x 7
	require.Equal(t, layout.Rect{X: 0, Y: 0, W: 60, H: 6}, Area(scr, false, false, 0))
	require.Equal(t, layout.Rect{X: 0, Y: 0, W: 60, H: 5}, Area(scr, true, false, 0))
	require.Equal(t, layout.Rect{X: 21, Y: 0, W: 39, H: 6}, Area(scr, false, true, 0))
	require.Equal(t, layout.Rect{X: 31, Y: 0, W: 29, H: 6}, Area(scr, false, true, 30), "asked for: up to half the screen")
}

// The keys of a command that is not finished are shown at the right of the
// bottom row, in a column of ten that starts at the same place every time.
func TestDrawPendingKeys(t *testing.T) {
	scr := newScreen(t, 30, 3) // 5 rows: the bottom one is 4
	Draw(scr, text.New([]byte("abc")), 0, at(0), mode.Normal, ao, Status{Pending: "2mi"})
	bottom := []rune(rowText(scr, 4))
	require.Equal(t, "2mi", strings.TrimSpace(string(bottom[20:])))
	require.Equal(t, "", strings.TrimSpace(string(bottom[:20])), "nothing else on the row")

	Draw(scr, text.New([]byte("abc")), 0, at(0), mode.Normal, ao, Status{Pending: "g"})
	bottom = []rune(rowText(scr, 4))
	require.Equal(t, 'g', bottom[20], "the same column for any length")
	require.Equal(t, "", strings.TrimSpace(string(bottom[21:])), "the 2mi from the frame before is gone")
}

// Too many keys show their last ten; a message in the way hides them; the
// command line owns the row in command mode.
func TestDrawPendingKeysFit(t *testing.T) {
	scr := newScreen(t, 30, 3)
	Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Pending: "123456789012345"})
	require.Equal(t, "6789012345", strings.TrimSpace(string([]rune(rowText(scr, 4))[20:])))

	Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Pending: "2g", Message: "a message that is rather long"})
	require.NotContains(t, rowText(scr, 4), "2g")

	Draw(scr, text.New(nil), 0, at(0), mode.Command, ao, Status{Pending: "2g"})
	require.NotContains(t, rowText(scr, 4), "2g")
}

// numbers reads the gutter's number column of the first n rows.
func numbers(scr tcell.Screen, n int) []string {
	out := make([]string, n)
	for y := range n {
		out[y] = strings.TrimSpace(string(runeAt(scr, signWidth, y)))
	}
	return out
}

const sixLines = "a\nb\nc\nd\ne\nf"

// Relative numbers count from the cursor's line, which keeps its own number.
func TestDrawRelativeNumbers(t *testing.T) {
	scr := newScreen(t, 20, 6)
	// the cursor on the third line, offset 4
	Draw(scr, text.New([]byte(sixLines)), 0, at(4), mode.Normal, ao, Status{Relative: true})
	require.Equal(t, []string{"2", "1", "3", "1", "2", "3"}, numbers(scr, 6))

	Draw(scr, text.New([]byte(sixLines)), 0, at(4), mode.Normal, ao, Status{})
	require.Equal(t, []string{"1", "2", "3", "4", "5", "6"}, numbers(scr, 6), "absolute without the option")
}

// While typing the lines are numbered from the top, as in Helix.
func TestDrawRelativeNumbersInInsert(t *testing.T) {
	scr := newScreen(t, 20, 6)
	Draw(scr, text.New([]byte(sixLines)), 0, at(4), mode.Insert, ao, Status{Relative: true})
	require.Equal(t, []string{"1", "2", "3", "4", "5", "6"}, numbers(scr, 6))
}

// Scrolled, the distance still runs to the cursor's line, off the screen
// or not.
func TestDrawRelativeNumbersScrolled(t *testing.T) {
	scr := newScreen(t, 20, 3)
	Draw(scr, text.New([]byte(sixLines)), 3, at(0), mode.Normal, ao, Status{Relative: true})
	require.Equal(t, []string{"3", "4", "5"}, numbers(scr, 3), "cursor on line 1, three above the top")
}

// A folded stretch counts as one line, the way 5j goes over it.
func TestDrawRelativeNumbersOverAFold(t *testing.T) {
	var folds view.Folds
	folds.Add(view.Fold{Start: 1, End: 3}) // b with c and d hidden
	scr := newScreen(t, 20, 4)
	Draw(scr, text.New([]byte(sixLines)), 0, at(0), mode.Normal, ao, Status{Relative: true, Folds: &folds})
	// a (the cursor, its own number), b folded over c and d, e, f
	require.Equal(t, []string{"1", "1", "2", "3"}, numbers(scr, 4), "b is one line down, e two, f three")
}

// A window without the cursor has nothing to count from: absolute.
func TestDrawRelativeNumbersInOtherWindow(t *testing.T) {
	s := newScreen(t, 41, 8)
	tr := layout.New()
	tr.Split(1, layout.SideBySide)
	other := Pane{Buf: text.New([]byte(sixLines)), Sel: at(4), Status: Status{Relative: true}}
	Draw(s, text.New([]byte(sixLines)), 0, at(4), mode.Normal, ao, Status{
		Relative: true,
		Windows:  &Windows{Tree: tr, Active: 2, Others: map[int]Pane{1: other}},
	})
	left := make([]string, 6)
	right := make([]string, 6)
	for y := range 6 {
		left[y] = strings.TrimSpace(string(runeAt(s, 1, y)))
		right[y] = strings.TrimSpace(string(runeAt(s, 22, y)))
	}
	require.Equal(t, []string{"1", "2", "3", "4", "5", "6"}, left)
	require.Equal(t, []string{"2", "1", "3", "1", "2", "3"}, right)
}

// The panel's width: the default is 30 but a third of the screen; one asked
// for is kept up to half of it, and never narrower than 8.
func TestTreeWidth(t *testing.T) {
	require.Equal(t, 30, treeWidth(0, 120))
	require.Equal(t, 20, treeWidth(0, 60))
	require.Equal(t, 45, treeWidth(45, 120))
	require.Equal(t, 30, treeWidth(45, 60), "half of the screen")
	require.Equal(t, 8, treeWidth(2, 120))
}

// A window without the cursor shows plain text: no cursor, no selection,
// no band on a line, as in Helix. Its cursor and selection are still its own.
func TestDrawInactiveWindowIsPlain(t *testing.T) {
	scr := newScreen(t, 41, 8)
	tr := layout.New()
	tr.Split(1, layout.SideBySide)
	other := Pane{
		Buf:    text.New([]byte("alpha\nbeta")),
		Sel:    text.Single(text.Range{Anchor: 0, Head: 5}), // "alpha" selected
		Status: Status{Path: "a.txt"},
	}
	Draw(scr, text.New([]byte("gamma")), 0, at(1), mode.Normal, ao, Status{
		Path:    "b.txt",
		Windows: &Windows{Tree: tr, Active: 2, Others: map[int]Pane{1: other}},
	})
	u := newUI(ao)
	plain := u.base.Tcell()
	for x := textCol; x < textCol+5; x++ {
		_, st, _ := scr.Get(x, 0)
		require.Equal(t, plain, st, "column %d of the inactive window", x)
	}
}
