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

func newline(src string, at int) (string, int) {
	buf := text.New([]byte(src))
	r := Newline(buf, text.Range{Anchor: at, Head: at}, "\t")
	return buf.String(), r.Head
}

// Enter keeps the indent, adds a level after an opener and opens a
// bracket pair onto three lines.
func TestNewline(t *testing.T) {
	s, c := newline("\tfoo", 4)
	require.Equal(t, "\tfoo\n\t", s)
	require.Equal(t, 6, c)

	s, c = newline("\tif x {", 7)
	require.Equal(t, "\tif x {\n\t\t", s)
	require.Equal(t, 10, c)

	s, c = newline("\tf() {}", 6)
	require.Equal(t, "\tf() {\n\t\t\n\t}", s)
	require.Equal(t, 9, c, "the cursor on the middle line")

	s, _ = newline("\t\tx", 1)
	require.Equal(t, "\t\n\t\tx", s, "inside the indent: only what is left of the cursor")

	s, _ = newline("say \"", 5)
	require.Equal(t, "say \"\n", s, "a quote opens nothing")
}
