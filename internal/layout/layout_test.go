package layout

import (
	"testing"

	"github.com/stretchr/testify/require"
)

var screen = Rect{0, 0, 81, 24}

// One window gets the whole area.
func TestSingleWindowFillsTheArea(t *testing.T) {
	tr := New()
	require.Equal(t, []int{1}, tr.IDs())
	require.Equal(t, map[int]Rect{1: screen}, tr.Rects(screen))
}

// A side-by-side split spends one column on the separator: 81 = 40 + 1 + 40.
func TestSideBySideLeavesAColumnForTheSeparator(t *testing.T) {
	tr := New()
	two := tr.Split(1, SideBySide)
	require.Equal(t, 2, two)
	rects := tr.Rects(screen)
	require.Equal(t, Rect{0, 0, 40, 24}, rects[1])
	require.Equal(t, Rect{41, 0, 40, 24}, rects[2])
	require.Equal(t, []Rect{{40, 0, 1, 24}}, tr.Separators(screen))
}

// Stacked windows share the height and need no separator: each has its own
// statusline row inside its rect.
func TestStackedSplitsTheHeight(t *testing.T) {
	tr := New()
	tr.Split(1, Stacked)
	rects := tr.Rects(screen)
	require.Equal(t, Rect{0, 0, 81, 12}, rects[1])
	require.Equal(t, Rect{0, 12, 81, 12}, rects[2])
	require.Empty(t, tr.Separators(screen))
}

// An odd leftover goes to the first windows: 25 rows over three = 9, 8, 8.
func TestLeftoverCellsGoToTheFirstWindows(t *testing.T) {
	tr := New()
	tr.Split(1, Stacked)
	tr.Split(2, Stacked)
	rects := tr.Rects(Rect{0, 0, 10, 25})
	require.Equal(t, 9, rects[1].H)
	require.Equal(t, 8, rects[2].H)
	require.Equal(t, 8, rects[3].H)
	require.Equal(t, 17, rects[3].Y)
}

// Splitting along the axis the window's split already runs along makes a
// sibling, not a nest: three in a row take a third each.
func TestSameAxisSplitAddsASibling(t *testing.T) {
	tr := New()
	tr.Split(1, SideBySide)
	three := tr.Split(1, SideBySide)
	// the new window sits right after the one split, before the old second
	require.Equal(t, []int{1, three, 2}, tr.IDs())
	rects := tr.Rects(Rect{0, 0, 32, 5}) // 32 - 2 separators = 30 = 10 each
	require.Equal(t, 10, rects[1].W)
	require.Equal(t, 10, rects[three].W)
	require.Equal(t, 10, rects[2].W)
}

// A split across the other axis nests: the nest counts as one part of the row.
func TestCrossAxisSplitNests(t *testing.T) {
	tr := New()
	tr.Split(1, SideBySide) // 1 | 2
	three := tr.Split(2, Stacked)
	rects := tr.Rects(screen)
	require.Equal(t, Rect{0, 0, 40, 24}, rects[1])
	require.Equal(t, Rect{41, 0, 40, 12}, rects[2])
	require.Equal(t, Rect{41, 12, 40, 12}, rects[three])
}

func TestSplitOfAMissingWindowDoesNothing(t *testing.T) {
	tr := New()
	require.Zero(t, tr.Split(9, Stacked))
	require.Equal(t, 1, tr.Len())
}

// Closing hands the focus to the window before it, or after it when it was first.
func TestCloseGivesFocusToTheNeighbour(t *testing.T) {
	tr := New()
	tr.Split(1, SideBySide)
	tr.Split(2, SideBySide) // 1 2 3
	focus, ok := tr.Close(2)
	require.True(t, ok)
	require.Equal(t, 1, focus)
	focus, ok = tr.Close(1)
	require.True(t, ok)
	require.Equal(t, 3, focus)
	require.Equal(t, []int{3}, tr.IDs())
}

func TestTheLastWindowCannotBeClosed(t *testing.T) {
	tr := New()
	_, ok := tr.Close(1)
	require.False(t, ok)
	require.Equal(t, []int{1}, tr.IDs())
}

// Closing the only window of a nest dissolves it: what is left fills the
// space, and a row that ends up inside a row is merged into it.
func TestCloseDissolvesAndFlattensNests(t *testing.T) {
	tr := New()
	tr.Split(1, SideBySide) // 1 | 2
	tr.Split(2, Stacked)    // 1 | (2 / 3)
	tr.Split(3, SideBySide) // 1 | (2 / (3 | 4))
	_, ok := tr.Close(2)    // 1 | (3 | 4) -> 1 | 3 | 4
	require.True(t, ok)
	rects := tr.Rects(Rect{0, 0, 32, 5})
	require.Equal(t, 10, rects[1].W)
	require.Equal(t, 10, rects[3].W)
	require.Equal(t, 10, rects[4].W)
}

func TestOnlyKeepsOneWindow(t *testing.T) {
	tr := New()
	tr.Split(1, SideBySide)
	tr.Split(2, Stacked)
	tr.Only(2)
	require.Equal(t, []int{2}, tr.IDs())
	require.Equal(t, screen, tr.Rects(screen)[2])
}

func TestCycleWraps(t *testing.T) {
	tr := New()
	tr.Split(1, SideBySide)
	tr.Split(2, SideBySide)
	require.Equal(t, 2, tr.Cycle(1, 1))
	require.Equal(t, 1, tr.Cycle(3, 1))
	require.Equal(t, 3, tr.Cycle(1, -1))
}

// 1 | (2 / 3): from 1 the right neighbour is whichever of 2 and 3 shares
// more of its edge, the upper on a tie; from 3 up is 2, left is 1.
func TestNeighbor(t *testing.T) {
	tr := New()
	tr.Split(1, SideBySide)
	tr.Split(2, Stacked)
	right, ok := tr.Neighbor(screen, 1, Right)
	require.True(t, ok)
	require.Equal(t, 2, right)

	up, ok := tr.Neighbor(screen, 3, Up)
	require.True(t, ok)
	require.Equal(t, 2, up)
	left, ok := tr.Neighbor(screen, 3, Left)
	require.True(t, ok)
	require.Equal(t, 1, left)

	_, ok = tr.Neighbor(screen, 1, Left)
	require.False(t, ok, "nothing left of the left edge")
	_, ok = tr.Neighbor(screen, 2, Up)
	require.False(t, ok)
	down, ok := tr.Neighbor(screen, 2, Down)
	require.True(t, ok)
	require.Equal(t, 3, down)
}

// The neighbour is the nearest one, not just any in that direction.
func TestNeighborIsTheNearest(t *testing.T) {
	tr := New()
	tr.Split(1, SideBySide)
	tr.Split(2, SideBySide) // 1 2 3
	left, _ := tr.Neighbor(screen, 3, Left)
	require.Equal(t, 2, left)
}

// Closing the last window of a row hands the focus to the one before it,
// not past the end.
func TestCloseTheLastWindowOfTwo(t *testing.T) {
	tr := New()
	tr.Split(1, SideBySide)
	focus, ok := tr.Close(2)
	require.True(t, ok)
	require.Equal(t, 1, focus)
	require.Equal(t, []int{1}, tr.IDs())
}
