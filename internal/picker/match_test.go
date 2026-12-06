package picker

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Every query rune must show up in order; gaps are allowed. Pos are rune
// indices, not bytes: the eye highlights runes.
func TestMatch(t *testing.T) {
	cases := []struct {
		name, query, cand string
		ok                bool
		pos               []int
	}{
		{"empty query matches all", "", "abc", true, nil},
		{"prefix", "ab", "abc", true, []int{0, 1}},
		{"gaps", "ac", "abc", true, []int{0, 2}},
		{"order matters", "ba", "abc", false, nil},
		{"missing rune", "abd", "abc", false, nil},
		{"lower ignores case", "rd", "README", true, []int{0, 3}},
		{"a capital is exact", "Rd", "README", false, nil},
		{"a capital matches exactly", "RE", "README", true, []int{0, 1}},
		// ё is 2 bytes, but index 1 among runes
		{"cyrillic runes", "ёж", "ёж.txt", true, []int{0, 1}},
		// the window hugs the end: "ab" in "a_xab" takes the last pair
		{"tightest window", "ab", "a_xab", true, []int{3, 4}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, pos, ok := Match(c.query, c.cand)
			require.Equal(t, c.ok, ok)
			require.Equal(t, c.pos, pos)
		})
	}
}

// What the ranking rests on: adjacent runes beat scattered ones, a word's
// start beats its middle.
func TestMatchScore(t *testing.T) {
	score := func(q, c string) int {
		s, _, ok := Match(q, c)
		require.True(t, ok, "%q in %q", q, c)
		return s
	}
	require.Greater(t, score("buf", "buffer.go"), score("buf", "b_u_f.go"), "consecutive")
	require.Greater(t, score("b", "text/buffer.go"), score("b", "abc.go"), "after a slash")
	require.Greater(t, score("b", "foo_bar"), score("b", "foobar"), "after _")
	require.Greater(t, score("b", "fooBar"), score("b", "foobar"), "camelCase")
}
