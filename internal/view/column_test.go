package view

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Column converts a line offset into a column: the cell where the rune at
// that offset starts, counted from the start of the text. It must agree
// with how render.Draw lays a line out: a rune is one cell, a tab jumps
// to the next multiple of TabWidth.
func TestColumn(t *testing.T) {
	cases := []struct {
		name    string
		line    string
		lineOff int
		want    int
	}{
		{"empty line", "", 0, 0},
		{"start of line", "abc", 0, 0},
		{"ascii is one cell per byte", "abc", 1, 1},
		// past the last rune: where the '\n' cell (or append) sits
		{"end of line", "abc", 3, 3},
		// a tab: ON it you are at its first cell, AFTER it at the next stop
		{"on a tab at line start", "\tx", 0, 0},
		{"after a tab at line start", "\tx", 1, 4},
		{"end of line after a tab", "\tx", 2, 5},
		{"after a tab mid stop", "ab\tc", 3, 4},
		{"after a tab exactly on stop", "abcd\te", 5, 8},
		// cyrillic: 2 bytes, 1 cell
		{"cyrillic second rune", "пр", 2, 1},
		{"cyrillic end of line", "пр", 4, 2},
		{"tab after cyrillic", "п\tx", 3, 4},
		{"invalid byte is one cell", "\xffa", 1, 1},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, Column([]byte(c.line), c.lineOff))
		})
	}
}

// LineOffset is the inverse of Column: a column back to the line offset
// of the rune drawn there. A column inside a tab's span belongs to the
// tab; a column past the end of the line clamps to the line's end.
func TestLineOffset(t *testing.T) {
	cases := []struct {
		name string
		line string
		col  int
		want int
	}{
		{"empty line", "", 0, 0},
		{"empty line clamps", "", 5, 0},
		{"ascii is one byte per cell", "abc", 1, 1},
		{"end of line", "abc", 3, 3},
		// a short target line: j from column 10 lands on the '\n' cell
		{"past the end clamps", "abc", 10, 3},
		// the tab in "\tx" spans columns 0..3: every one of them is the tab
		{"first cell of a tab", "\tx", 0, 0},
		{"inside a tab", "\tx", 2, 0},
		{"last cell of a tab", "\tx", 3, 0},
		{"right after a tab", "\tx", 4, 1},
		{"inside a tab mid stop", "ab\tc", 3, 2},
		{"after a tab mid stop", "ab\tc", 4, 3},
		// cyrillic: column 1 is the rune at line offset 2
		{"cyrillic second rune", "пр", 1, 2},
		{"cyrillic end of line", "пр", 2, 4},
		{"inside a tab after cyrillic", "п\tx", 2, 2},
		{"after a tab after cyrillic", "п\tx", 4, 3},
		{"invalid byte is one cell", "\xffa", 1, 1},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, LineOffset([]byte(c.line), c.col))
		})
	}
}

// For every rune start (and the end of the line), Column then LineOffset
// comes back to the same line offset: the two functions agree on the layout.
func TestColumnLineOffsetRoundTrip(t *testing.T) {
	for _, line := range []string{"", "abc", "\tx", "ab\tc", "п\tx\tпр", "\xffa"} {
		starts := []int{}
		for i := range line {
			starts = append(starts, i)
		}
		starts = append(starts, len(line))

		for _, off := range starts {
			require.Equal(t, off, LineOffset([]byte(line), Column([]byte(line), off)), "%q line offset %d", line, off)
		}
	}
}
