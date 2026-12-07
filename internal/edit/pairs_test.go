package edit

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

func typed(src string, at int, ch rune) (string, int) {
	buf := text.New([]byte(src))
	r := TypePair(buf, text.Range{Anchor: at, Head: at}, ch)
	return buf.String(), r.Head
}

// An opener brings its closer, the cursor between; a closer typed before
// itself is stepped over; quotes after a word stay single.
func TestTypePair(t *testing.T) {
	s, c := typed("", 0, '(')
	require.Equal(t, "()", s)
	require.Equal(t, 1, c)

	s, c = typed("()", 1, ')')
	require.Equal(t, "()", s, "stepped over, nothing added")
	require.Equal(t, 2, c)

	s, c = typed("x ", 1, '{')
	require.Equal(t, "x{} ", s, "before a space")
	require.Equal(t, 2, c)

	s, _ = typed("ab", 0, '(')
	require.Equal(t, "(ab", s, "not before a word")

	s, _ = typed("don", 3, '\'')
	require.Equal(t, "don'", s, "an apostrophe is not a quote")
	s, c = typed("x = ", 4, '"')
	require.Equal(t, `x = ""`, s)
	require.Equal(t, 5, c)
	s, c = typed(`""`, 1, '"')
	require.Equal(t, `""`, s, "the closing quote steps over")
	require.Equal(t, 2, c)

	s, _ = typed("a", 1, ')')
	require.Equal(t, "a)", s, "a lone closer is text")

}

func TestBackspacePair(t *testing.T) {
	buf := text.New([]byte("f()"))
	r := BackspacePair(buf, text.Range{Anchor: 2, Head: 2})
	require.Equal(t, "f", buf.String())
	require.Equal(t, 1, r.Head)

	buf = text.New([]byte("f(x)"))
	BackspacePair(buf, text.Range{Anchor: 3, Head: 3})
	require.Equal(t, "f()", buf.String(), "not between a pair: one rune")
}
