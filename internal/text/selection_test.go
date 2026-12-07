package text

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func rg(anchor, head int) Range { return Range{Anchor: anchor, Head: head} }

// Ranges come out in text order whatever order they went in, and the
// primary index follows its range to the new place.
func TestSelectionSorts(t *testing.T) {
	s := NewSelection([]Range{rg(8, 9), rg(0, 2), rg(4, 5)}, 0)

	require.Equal(t, []Range{rg(0, 2), rg(4, 5), rg(8, 9)}, s.Ranges())
	require.Equal(t, rg(8, 9), s.Primary())
	require.Equal(t, 2, s.PrimaryIndex())
}

// Overlapping ranges merge; touching ones don't. Two cursors on one
// offset are one cursor.
func TestSelectionMerges(t *testing.T) {
	cases := []struct {
		name string
		in   []Range
		want []Range
	}{
		{"overlap", []Range{rg(0, 4), rg(2, 6)}, []Range{rg(0, 6)}},
		{"inside", []Range{rg(0, 8), rg(2, 3)}, []Range{rg(0, 8)}},
		{"touching stays", []Range{rg(0, 2), rg(2, 4)}, []Range{rg(0, 2), rg(2, 4)}},
		{"same cursor", []Range{rg(3, 3), rg(3, 3)}, []Range{rg(3, 3)}},
		{"neighbour cursors stay", []Range{rg(3, 3), rg(4, 4)}, []Range{rg(3, 3), rg(4, 4)}},
		{"cursor inside a range", []Range{rg(0, 5), rg(2, 2)}, []Range{rg(0, 5)}},
		{"backward pair stays backward", []Range{rg(4, 0), rg(6, 2)}, []Range{rg(6, 0)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, NewSelection(c.in, 0).Ranges())
		})
	}
}

// When the primary is swallowed by a merge, the merged range is primary.
func TestSelectionMergeKeepsPrimary(t *testing.T) {
	s := NewSelection([]Range{rg(0, 4), rg(2, 6), rg(9, 10)}, 1)
	require.Equal(t, []Range{rg(0, 6), rg(9, 10)}, s.Ranges())
	require.Equal(t, rg(0, 6), s.Primary())
}

// Transform runs f on every range and re-normalizes: two cursors that a
// motion brings together become one.
func TestSelectionTransform(t *testing.T) {
	s := NewSelection([]Range{rg(0, 0), rg(2, 2)}, 1)
	got := s.Transform(func(r Range) Range { return Range{Anchor: 5, Head: 5} })
	require.Equal(t, 1, got.Len())
	require.Equal(t, rg(5, 5), got.Primary())
}

func TestSelectionKeepAndRemovePrimary(t *testing.T) {
	s := NewSelection([]Range{rg(0, 1), rg(2, 3), rg(4, 5)}, 1)

	require.Equal(t, Single(rg(2, 3)), s.KeepPrimary())

	rest, ok := s.RemovePrimary()
	require.True(t, ok)
	require.Equal(t, []Range{rg(0, 1), rg(4, 5)}, rest.Ranges())
	// the next one slides into the removed one's place and is primary
	require.Equal(t, rg(4, 5), rest.Primary())

	// the last one is never removed
	_, ok = Single(rg(0, 1)).RemovePrimary()
	require.False(t, ok)
}

// Removing the last range hands primary to the new last one.
func TestSelectionRemoveLastPrimary(t *testing.T) {
	s := NewSelection([]Range{rg(0, 1), rg(2, 3)}, 1)
	rest, _ := s.RemovePrimary()
	require.Equal(t, rg(0, 1), rest.Primary())
}

// Primary hops through the ranges and wraps at both ends.
func TestSelectionRotatePrimary(t *testing.T) {
	s := NewSelection([]Range{rg(0, 1), rg(2, 3), rg(4, 5)}, 0)
	require.Equal(t, rg(2, 3), s.RotatePrimary(1).Primary())
	require.Equal(t, rg(4, 5), s.RotatePrimary(-1).Primary())
	require.Equal(t, rg(0, 1), s.RotatePrimary(3).Primary())
}

// The zero Selection is one cursor at 0, usable as is, like the zero Range.
func TestSelectionZeroValue(t *testing.T) {
	var s Selection
	require.Equal(t, Range{}, s.Primary())
	require.Equal(t, 1, s.Len())
	require.Equal(t, []Range{{}}, s.Ranges())
	require.Equal(t, rg(3, 3), s.Transform(func(Range) Range { return rg(3, 3) }).Primary())
}
