package edit

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

func join(src string, a, h int, comment string, space bool) (string, text.Range) {
	buf := text.New([]byte(src))
	r := Join(buf, text.Range{Anchor: a, Head: h}, comment, space)
	return buf.String(), r
}

// J on a cursor takes the next line up, the indent gone, one space left.
func TestJoin(t *testing.T) {
	s, r := join("one\n   two\nthree\n", 1, 1, "", false)
	require.Equal(t, "one two\nthree\n", s)
	require.Equal(t, 3, r.Head, "the cursor on the join")

	s, _ = join("a\nb\nc\nd\n", 0, 5, "", false) // "a\nb\nc" selected
	require.Equal(t, "a b c\nd\n", s, "every line the selection touches")

	s, _ = join("a\n\nb\n", 0, 0, "", false)
	require.Equal(t, "a\nb\n", s, "a blank line adds no space")

	s, _ = join("last", 0, 0, "", false)
	require.Equal(t, "last", s, "nothing below")
	s, _ = join("one\ntwo\n", 4, 4, "", false)
	require.Equal(t, "one\ntwo\n", s, "the last line has none below; the final \\n stays")

	s, _ = join("// a\n// b\n// c\n", 0, 0, "//", false)
	require.Equal(t, "// a b\n// c\n", s, "the second comment mark goes")
	s, _ = join("x\n// b\n", 0, 0, "//", false)
	require.Equal(t, "x // b\n", s, "a comment after code stays")

	_, r = join("a\nb\nc\n", 0, 5, "", true)
	require.Equal(t, text.Range{Anchor: 1, Head: 4}, r, "A-J selects from the first space to the last")
}

func TestMapText(t *testing.T) {
	buf := text.New([]byte("abc DEF"))
	r := MapText(buf, text.Range{Anchor: 0, Head: 7}, SwapCase)
	require.Equal(t, "ABC def", buf.String())
	require.Equal(t, text.Range{Anchor: 0, Head: 7}, r)
	MapText(buf, text.Range{Anchor: 0, Head: 0}, SwapCase)
	require.Equal(t, "aBC def", buf.String(), "a cursor takes its rune")
}

func TestExtendShrinkLines(t *testing.T) {
	buf := text.New([]byte("one\ntwo\nthree\n"))
	require.Equal(t, text.Range{Anchor: 4, Head: 8}, ExtendToLines(buf, text.Range{Anchor: 5, Head: 6}))
	require.Equal(t, text.Range{Anchor: 0, Head: 8}, ExtendToLines(buf, text.Range{Anchor: 2, Head: 6}), "across two lines")

	require.Equal(t, text.Range{Anchor: 4, Head: 8}, ShrinkToLines(buf, text.Range{Anchor: 2, Head: 10}), "only the whole middle line")
	require.Equal(t, text.Range{Anchor: 5, Head: 6}, ShrinkToLines(buf, text.Range{Anchor: 5, Head: 6}), "no whole line: as it is")
}

func TestBlankLines(t *testing.T) {
	buf := text.New([]byte("ab\ncd\n"))
	r := BlankLines(buf, text.Range{Anchor: 4, Head: 4}, 2, false)
	require.Equal(t, "ab\n\n\ncd\n", buf.String())
	require.Equal(t, 6, r.Head, "the cursor stays on its rune")
	buf = text.New([]byte("ab\ncd\n"))
	r = BlankLines(buf, text.Range{Anchor: 1, Head: 1}, 1, true)
	require.Equal(t, "ab\n\ncd\n", buf.String())
	require.Equal(t, 1, r.Head)
}
