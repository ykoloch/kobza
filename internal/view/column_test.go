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
