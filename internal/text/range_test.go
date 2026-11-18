package text

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Head is exclusive: a forward range [2, 5) covers bytes 2, 3, 4,
// so the block sits on the last covered rune, which starts at 4 in ASCII
// but further left after a multi-byte rune.
func TestRangeCursor(t *testing.T) {
	cases := []struct {
		name    string
		content string
		r       Range
		want    int
	}{
		{"zero value is a cursor at 0", "", Range{}, 0},
		{"collapsed sits on head", "hello", Range{Anchor: 3, Head: 3}, 3},
		{"forward sits on the last covered byte", "hello", Range{Anchor: 2, Head: 5}, 4},
		{"forward one byte wide sits on that byte", "hello", Range{Anchor: 3, Head: 4}, 3},
		{"backward sits on head", "hello", Range{Anchor: 5, Head: 2}, 2},
		// "т" is bytes 10-11: Head-1 = 11 would be its tail
		{"forward after cyrillic sits on its start", "привет.мир", Range{Anchor: 0, Head: 12}, 10},
		{"forward one cyrillic rune wide", "пр", Range{Anchor: 0, Head: 2}, 0},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, c.r.Cursor(New([]byte(c.content))))
		})
	}
}
