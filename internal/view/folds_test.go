package view

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// lines 2..4 folded under 2 (3 and 4 hidden), 8..9 under 8
func twoFolds() *Folds {
	f := &Folds{}
	f.Add(Fold{Start: 8, End: 9})
	f.Add(Fold{Start: 2, End: 4})
	return f
}

func TestFoldsHiddenNextPrev(t *testing.T) {
	f := twoFolds()
	require.False(t, f.Hidden(2), "the first line stays")
	require.True(t, f.Hidden(3))
	require.True(t, f.Hidden(4))
	require.False(t, f.Hidden(5))
	require.Equal(t, 5, f.Next(2), "over the fold")
	require.Equal(t, 2, f.Next(1))
	require.Equal(t, 2, f.Prev(5), "from below the fold up: its first line")
	require.Equal(t, 7, f.Prev(8))
	require.Equal(t, 10, f.Next(8))

	var nilFolds *Folds
	require.False(t, nilFolds.Hidden(3))
	require.Equal(t, 4, nilFolds.Next(3))
}

// Visible and LineAt are inverses on the lines that show.
func TestFoldsVisible(t *testing.T) {
	f := twoFolds()
	want := map[int]int{0: 0, 1: 1, 2: 2, 5: 3, 6: 4, 7: 5, 8: 6, 10: 7}
	for line, v := range want {
		require.Equal(t, v, f.Visible(line), "Visible(%d)", line)
		require.Equal(t, line, f.LineAt(v), "LineAt(%d)", v)
	}
}

// A fold inside another is not kept, one around it replaces; a fold of
// one line hides nothing.
func TestFoldsAdd(t *testing.T) {
	f := &Folds{}
	f.Add(Fold{Start: 2, End: 3})
	f.Add(Fold{Start: 2, End: 8})
	require.Equal(t, 1, f.Len(), "the outer replaces")
	f.Add(Fold{Start: 4, End: 5})
	require.Equal(t, 1, f.Len(), "inside a closed one: not kept")
	f.Add(Fold{Start: 6, End: 6})
	require.Equal(t, 1, f.Len())
	require.True(t, f.Remove(5), "any line of the fold opens it")
	require.Equal(t, 0, f.Len())
}

func TestRowsSkipFolded(t *testing.T) {
	buf := text.New([]byte("a\nb\nc\nd\ne\n"))
	f := &Folds{}
	f.Add(Fold{Start: 1, End: 3})
	var lines []int
	var folded []int
	for r := range (Layout{Buf: buf, Folds: f}).Rows(Pos{}) {
		lines = append(lines, r.Line)
		folded = append(folded, r.Folded)
	}
	require.Equal(t, []int{0, 1, 4, 5}, lines, "2 and 3 hidden; the empty last line shows")
	require.Equal(t, []int{0, 2, 0, 0}, folded)

	lines = nil
	for r := range (Layout{Buf: buf}).Rows(Pos{Line: 4}) {
		lines = append(lines, r.Line)
	}
	require.Equal(t, []int{4, 5}, lines, "from top, no folds")
}

func TestCells(t *testing.T) {
	var got []Cell
	for c := range Cells([]byte("a\tb")) {
		got = append(got, c)
	}
	require.Equal(t, []Cell{{0, 'a', 0, 1}, {1, '\t', 1, 4}, {2, 'b', 4, 5}}, got)
	require.Equal(t, 5, Width([]byte("a\tb")))
}

// The scroll margins count lines on the screen: folded ones don't take room.
func TestScrollFolded(t *testing.T) {
	ScrollOff = 0
	defer func() { ScrollOff = 5 }()
	buf := text.New([]byte(strings.Repeat("x\n", 20)))
	f := &Folds{}
	f.Add(Fold{Start: 1, End: 10})
	l := Layout{Buf: buf, Folds: f}
	// screen of 3 rows: lines 0, 1(fold), 11, 12...; cursor on 12 is the 4th
	require.Equal(t, Pos{Line: 1}, l.Scroll(Pos{}, 3, Pos{Line: 12}), "top goes down to line 1: rows 1, 11, 12")
	require.Equal(t, Pos{}, l.Scroll(Pos{}, 3, Pos{Line: 11}), "11 is the third row: no scroll")
}
