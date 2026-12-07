package selection

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

func TestFlipForwardMerge(t *testing.T) {
	sel := text.NewSelection([]text.Range{{Anchor: 5, Head: 2}, {Anchor: 8, Head: 10}}, 0)
	flipped := Flip(sel).Ranges()
	require.Equal(t, text.Range{Anchor: 2, Head: 5}, flipped[0])
	require.Equal(t, text.Range{Anchor: 10, Head: 8}, flipped[1])
	fwd := Forward(sel).Ranges()
	require.Equal(t, text.Range{Anchor: 2, Head: 5}, fwd[0])
	require.Equal(t, text.Range{Anchor: 8, Head: 10}, fwd[1])
	require.Equal(t, []text.Range{{Anchor: 2, Head: 10}}, Merge(sel).Ranges())
}

func TestTrim(t *testing.T) {
	buf := text.New([]byte("  ab  \n   \nc"))
	sel := text.NewSelection([]text.Range{{Anchor: 0, Head: 6}, {Anchor: 7, Head: 10}, {Anchor: 11, Head: 12}}, 0)
	got, ok := Trim(buf, sel)
	require.True(t, ok)
	require.Equal(t, []text.Range{{Anchor: 2, Head: 4}, {Anchor: 11, Head: 12}}, got.Ranges(), "the blank one goes")
	_, ok = Trim(buf, text.Single(text.Range{Anchor: 7, Head: 10}))
	require.False(t, ok)
}
