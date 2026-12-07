package motion

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// f selects up to and including the char, t up to before it, F and T
// the same going back; a count takes the n-th; none found leaves it.
func TestFindChar(t *testing.T) {
	buf := text.New([]byte("a,b,c\nd,e"))
	r, ok := FindChar(buf, at(0), ',', 1, true, false)
	require.True(t, ok)
	require.Equal(t, text.Range{Anchor: 0, Head: 2}, r, "f, selects \"a,\"")

	r, _ = FindChar(buf, at(0), ',', 2, true, false)
	require.Equal(t, text.Range{Anchor: 0, Head: 4}, r, "2f,")

	r, _ = FindChar(buf, at(0), ',', 1, true, true)
	require.Equal(t, text.Range{Anchor: 0, Head: 1}, r, "t, stops before the comma")

	r, _ = FindChar(buf, at(0), ',', 3, true, false)
	require.Equal(t, text.Range{Anchor: 0, Head: 8}, r, "across the line end")

	_, ok = FindChar(buf, at(0), 'z', 1, true, false)
	require.False(t, ok)

	r, ok = FindChar(buf, at(4), ',', 1, false, false)
	require.True(t, ok)
	require.Equal(t, text.Range{Anchor: 5, Head: 3}, r, "F, goes back over the cursor's rune")
	r, _ = FindChar(buf, at(4), ',', 1, false, true)
	require.Equal(t, text.Range{Anchor: 5, Head: 4}, r, "T,")
}

func TestLongWords(t *testing.T) {
	buf := text.New([]byte("foo.bar baz"))
	require.Equal(t, text.Range{Anchor: 0, Head: 8}, NextLongWordStart(buf, at(0)), "W jumps the dot")
	require.Equal(t, text.Range{Anchor: 0, Head: 3}, NextWordStart(buf, at(0)), "w stops at it")
	r := NextLongWordEnd(buf, at(0))
	require.Equal(t, 7, r.Head, "E to the end of foo.bar")
	r = PrevLongWordStart(buf, at(10))
	require.Equal(t, 8, r.Head, "B back to baz's start")
}

func TestGotoLine(t *testing.T) {
	buf := text.New([]byte("a\nbb\nc\n"))
	require.Equal(t, 2, GotoLine(buf, 1).Head)
	require.Equal(t, 5, GotoLine(buf, 99).Head, "clamped to the last real line")
}
