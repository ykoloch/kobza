package edit

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

func sel(a, h int) text.Selection { return text.Single(text.Range{Anchor: a, Head: h}) }

// Every line the selection touches gets the unit, blank lines stay blank,
// and the selection stays on the same text.
func TestIndent(t *testing.T) {
	buf := text.New([]byte("ab\n\ncd\nef\n"))
	s := Indent(buf, sel(1, 7), "  ", 1) // from 'b' to inside "cd"'s line
	require.Equal(t, "  ab\n\n  cd\nef\n", buf.String())
	r := s.Primary()
	require.Equal(t, "b\n\n  cd\n", string(buf.Slice(r.Anchor, r.Head)))
}

// A selection that ends at the very start of a line doesn't take it.
func TestIndentStopsAtLineStart(t *testing.T) {
	buf := text.New([]byte("ab\ncd\n"))
	Indent(buf, sel(0, 3), "\t", 1) // "ab\n" selected
	require.Equal(t, "\tab\ncd\n", buf.String())
}

// Two selections on one line indent it once; a count repeats the unit.
func TestIndentOncePerLine(t *testing.T) {
	buf := text.New([]byte("abcd\n"))
	s := text.NewSelection([]text.Range{{Anchor: 0, Head: 1}, {Anchor: 2, Head: 3}}, 0)
	Indent(buf, s, "\t", 1)
	require.Equal(t, "\tabcd\n", buf.String())

	buf = text.New([]byte("x\n"))
	Indent(buf, sel(0, 0), " ", 3)
	require.Equal(t, "   x\n", buf.String())
}

// Unindent takes a tab, or up to a unit's width of spaces, per level and
// stops at the text; lines with nothing to take are untouched.
func TestUnindent(t *testing.T) {
	buf := text.New([]byte("\tab\n      cd\n  ef\ngh\n"))
	s := Unindent(buf, sel(0, 20), "    ", 4, 1)
	require.Equal(t, "ab\n  cd\nef\ngh\n", buf.String())
	require.Equal(t, 0, s.Primary().Anchor)

	buf = text.New([]byte("\t\t  x\n"))
	Unindent(buf, sel(0, 0), "\t", 4, 2)
	require.Equal(t, "  x\n", buf.String(), "two levels = two tabs")
}

// The cursor in the removed whitespace is pulled back to the cut.
func TestUnindentCursorInIndent(t *testing.T) {
	buf := text.New([]byte("    x\n"))
	s := Unindent(buf, sel(2, 2), "    ", 4, 1)
	require.Equal(t, 0, s.Primary().Head)
	require.Equal(t, "x\n", buf.String())
}
