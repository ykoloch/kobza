package edit

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// Commenting puts the token at the shallowest indent, skips blank lines,
// and doing it again takes it off; the selection stays on its text.
func TestToggleComment(t *testing.T) {
	buf := text.New([]byte("\tfoo\n\t\tbar\n\n\tbaz\n"))
	s := ToggleComment(buf, sel(0, 17), "//")
	require.Equal(t, "\t// foo\n\t// \tbar\n\n\t// baz\n", buf.String())
	r := s.Primary()
	require.Equal(t, 0, r.Anchor)

	ToggleComment(buf, s, "//")
	require.Equal(t, "\tfoo\n\t\tbar\n\n\tbaz\n", buf.String())
}

// If any line with text isn't commented, all of them are commented.
func TestToggleCommentMixed(t *testing.T) {
	buf := text.New([]byte("// a\nb\n"))
	ToggleComment(buf, sel(0, 7), "//")
	require.Equal(t, "// // a\n// b\n", buf.String())
}

// Uncommenting takes one space after the token, not two.
func TestUncommentSpaces(t *testing.T) {
	buf := text.New([]byte("#  x\n"))
	ToggleComment(buf, sel(0, 0), "#")
	require.Equal(t, " x\n", buf.String())
}

// Only blank lines selected: nothing happens.
func TestToggleCommentBlank(t *testing.T) {
	buf := text.New([]byte("\n\n"))
	ToggleComment(buf, sel(0, 1), "//")
	require.Equal(t, "\n\n", buf.String())
}

func TestToggleBlockComment(t *testing.T) {
	buf := text.New([]byte("a b c\n"))
	s := ToggleBlockComment(buf, sel(2, 3), "/*", "*/")
	require.Equal(t, "a /* b */ c\n", buf.String())
	r := s.Primary()
	require.Equal(t, "b", string(buf.Slice(r.Anchor, r.Head)), "still on its text")

	// unwrap what is wrapped
	buf = text.New([]byte("a /* b */ c\n"))
	ToggleBlockComment(buf, sel(2, 9), "/*", "*/")
	require.Equal(t, "a b c\n", buf.String())

	// a bare cursor takes its whole line
	buf = text.New([]byte("  call()\n"))
	ToggleBlockComment(buf, sel(4, 4), "/*", "*/")
	require.Equal(t, "  /* call() */\n", buf.String())
}
