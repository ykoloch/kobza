package view

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// wrapped is a layout in a 17 column window, the tests' wrap of Helix.
func wrapped(src string, f *Folds) Layout {
	return Layout{Buf: text.New([]byte(src)), Folds: f, Wrap: helix}
}

// scrollFolded is what scrolled the screen before rows existed: Scroll over
// the lines on the screen, hidden ones not counted. The oracle for the
// layout's Scroll.
func scrollFolded(top, height, line int, f *Folds) int {
	return f.LineAt(Scroll(f.Visible(top), height, f.Visible(line)))
}

// Without wrap, folds or not, the layout scrolls exactly like Scroll over
// the visible lines: the screen of unwrapped text is the old one.
func TestLayoutScrollMatchesOldScroll(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	buf := text.New([]byte(strings.Repeat("x\n", 60)))
	for range 3000 {
		ScrollOff = rng.Intn(7)
		f := &Folds{}
		for range rng.Intn(4) {
			s := rng.Intn(55)
			f.Add(Fold{Start: s, End: s + 1 + rng.Intn(8)})
		}
		visible := func() int {
			for {
				if n := rng.Intn(buf.LineCount()); !f.Hidden(n) {
					return n
				}
			}
		}
		top, cur, height := visible(), visible(), 1+rng.Intn(25)
		want := scrollFolded(top, height, cur, f)
		got := Layout{Buf: buf, Folds: f}.Scroll(Pos{Line: top}, height, Pos{Line: cur})
		require.Equal(t, Pos{Line: want}, got, "top %d cursor %d height %d so %d folds %v", top, cur, height, ScrollOff, f.All())
	}
	ScrollOff = 5
}

// A wrapped line is as many rows as it takes: the scroll counts rows, and
// can start in the middle of a line.
func TestLayoutScrollWrapped(t *testing.T) {
	ScrollOff = 0
	defer func() { ScrollOff = 5 }()
	// line 1 is 3 rows (the helix wrap), lines 0 and 2 are one
	l := wrapped("a\n"+strings.Repeat("foo ", 10)+"\nb\n", nil)
	require.Equal(t, 3, l.rowsIn(1))

	// a screen of 3 rows: the cursor on the line's last row is the 4th
	// row from the top, so the top moves down by one row, into the line
	require.Equal(t, Pos{1, 0}, l.Scroll(Pos{}, 3, Pos{1, 2}))
	require.Equal(t, Pos{1, 1}, l.Scroll(Pos{}, 3, Pos{2, 0}), "the top is in the middle of line 1")
	// and back: the cursor above the top
	require.Equal(t, Pos{1, 1}, l.Scroll(Pos{1, 2}, 3, Pos{1, 1}))
	require.Equal(t, Pos{0, 0}, l.Scroll(Pos{1, 1}, 3, Pos{0, 0}))
	// a stale position is clamped: a line that is now shorter
	require.Equal(t, Pos{0, 0}, l.Scroll(Pos{0, 7}, 3, Pos{0, 0}))
}

// Move and Step walk the rows, wrapped ones one by one, folded lines as one.
func TestLayoutMove(t *testing.T) {
	f := &Folds{}
	f.Add(Fold{Start: 2, End: 3})
	l := wrapped("a\n"+strings.Repeat("foo ", 10)+"\nfold\nhidden\nlast\n", f)
	require.Equal(t, Pos{1, 0}, l.Move(Pos{}, 1))
	require.Equal(t, Pos{1, 2}, l.Move(Pos{}, 3))
	require.Equal(t, Pos{2, 0}, l.Move(Pos{}, 4))
	require.Equal(t, Pos{4, 0}, l.Move(Pos{}, 5), "over the fold")
	require.Equal(t, Pos{5, 0}, l.Move(Pos{}, 100), "stops at the last row, the empty line after the last \\n")
	require.Equal(t, Pos{1, 2}, l.Move(Pos{4, 0}, -2), "into the line's last row, not its first")
	require.Equal(t, Pos{}, l.Move(Pos{4, 0}, -100))
	require.Equal(t, Pos{5, 0}, l.Last())
}

// RowOf and OffsetAt are each other's inverse on every cell of a wrapped
// line, and the cell after the text is on its last row.
func TestLayoutRowOfOffsetAt(t *testing.T) {
	line := strings.Repeat("foo ", 10)
	l := wrapped("a\n"+line+"\nb", nil)
	start := l.Buf.Offset(1, 0)
	for i := 0; i <= len(line); i++ {
		pos, x := l.RowOf(start + i)
		require.Equal(t, start+i, l.OffsetAt(pos, x), "offset %d is on row %v at column %d", i, pos, x)
	}
	// "foo " x4 fills the first row (16 columns); the next row starts at 16
	pos, x := l.RowOf(start + 16)
	require.Equal(t, Pos{1, 1}, pos)
	require.Equal(t, 1, x, "after the indicator")
	pos, _ = l.RowOf(start + 15)
	require.Equal(t, Pos{1, 0}, pos)
	pos, _ = l.RowOf(start + len(line))
	require.Equal(t, Pos{1, 2}, pos, "the cell after the text")

	// a column past a row's end gives its last rune, not the next row's first
	require.Equal(t, start+15, l.OffsetAt(Pos{1, 0}, 30))
	// a column in the indicator gives the row's first rune
	require.Equal(t, start+16, l.OffsetAt(Pos{1, 1}, 0))
	// ... and on the last row, past the end, the cell after the text
	require.Equal(t, start+len(line), l.OffsetAt(Pos{1, 2}, 30))
}

// Rows from the middle of a wrapped line start at that row; the last row of
// each line says so, and carries the fold.
func TestLayoutRows(t *testing.T) {
	f := &Folds{}
	f.Add(Fold{Start: 1, End: 2})
	l := wrapped("a\n"+strings.Repeat("foo ", 10)+"\nhidden\nz", f)
	type row struct {
		line, seg int
		last      bool
		folded    int
		content   string
	}
	var got []row
	for r := range l.Rows(Pos{1, 1}) {
		got = append(got, row{r.Line, r.Seg, r.Last, r.Folded, string(r.Content)})
	}
	require.Equal(t, []row{
		{1, 1, false, 0, "foo foo foo foo "},
		{1, 2, true, 1, "foo foo "},
		{3, 0, true, 0, "z"},
	}, got)
}
