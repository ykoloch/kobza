package text

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Head is exclusive: a forward range [2, 5) covers bytes 2, 3, 4,
// so the block sits on 4 — the last covered byte, not on Head.
func TestRangeCursor(t *testing.T) {
	cases := []struct {
		name string
		r    Range
		want int
	}{
		{"zero value is a cursor at 0", Range{}, 0},
		{"collapsed sits on head", Range{Anchor: 3, Head: 3}, 3},
		{"forward sits on the last covered byte", Range{Anchor: 2, Head: 5}, 4},
		{"forward one byte wide sits on that byte", Range{Anchor: 3, Head: 4}, 3},
		{"backward sits on head", Range{Anchor: 5, Head: 2}, 2},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, c.r.Cursor())
		})
	}
}
