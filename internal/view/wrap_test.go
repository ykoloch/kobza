package view

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// helix is the wrap of Helix's own doc_formatter tests: 17 columns, a word
// of 3 wraps whole, 4 columns of indent kept, "." for the indicator.
var helix = Wrap{On: true, MaxWrap: 3, MaxIndent: 4, Indicator: ".", Width: 17}

// drawn lays line out as the screen shows it: a row to a line of the
// result, the indicator and indent in front of the wrapped ones, and the
// cell after the text as a "$".
func drawn(w Wrap, line string) string {
	var rows []string
	segs := w.Segments([]byte(line))
	for i, s := range segs {
		row := strings.Repeat(" ", s.Indent) + w.Indicator[:s.X-s.Indent] + line[s.Start:s.End]
		if i == 0 {
			row = line[s.Start:s.End]
		}
		if i == len(segs)-1 {
			row += "$"
		}
		rows = append(rows, row)
	}
	return strings.Join(rows, "\n")
}

// Words are kept whole when they are short, so a row ends after a space or
// punctuation; the first row has no indicator, the next ones have.
func TestSegmentsWords(t *testing.T) {
	require.Equal(t,
		"foo foo foo foo \n.foo foo foo foo \n.foo foo $",
		drawn(helix, strings.Repeat("foo ", 10)))
	require.Equal(t,
		"fooo fooo fooo \n.fooo fooo fooo \n.fooo fooo fooo \n.fooo $",
		drawn(helix, strings.Repeat("fooo ", 10)),
		"16 columns would fit 'fooo ' three times and a 'f' of the fourth: it moves whole")
}

// A line that fits, the cell after its last rune included, is one row.
func TestSegmentsFit(t *testing.T) {
	require.Equal(t, "xxxxxxxxxxxxxxxx$", drawn(helix, strings.Repeat("x", 16)), "16 and the cursor's cell: 17")
	require.Len(t, helix.Segments([]byte(strings.Repeat("x", 16))), 1)
	require.Len(t, helix.Segments(nil), 1)
	off := helix
	off.On = false
	require.Len(t, off.Segments([]byte(strings.Repeat("x", 100))), 1, "wrap off: one row")
	narrow := helix
	narrow.Width = 10
	require.Len(t, narrow.Segments([]byte(strings.Repeat("x", 100))), 1, "too narrow a window is not wrapped")
}

// A line of exactly the width has no room for the cursor after it: that
// cell goes to a row of its own, as in Helix.
func TestSegmentsFullLineKeepsTheEndCell(t *testing.T) {
	require.Equal(t,
		"xxxxxxxx1xxxx2xxx\n.$",
		drawn(helix, "xxxxxxxx1xxxx2xxx"))
}

// A wrapped row keeps the line's indent when it is short enough, and the
// indicator comes after it.
func TestSegmentsIndent(t *testing.T) {
	require.Equal(t,
		"    foo1 foo2 \n    .foo3 foo4 \n    .foo5 foo6 $",
		drawn(helix, "    foo1 foo2 foo3 foo4 foo5 foo6 "))
	// 6 columns of indent are more than may be kept (4): the row starts at the edge
	require.Equal(t,
		"      foo1 foo2 \n.foo3 foo4 foo5 \n.foo6 $",
		drawn(helix, "      foo1 foo2 foo3 foo4 foo5 foo6 "))
}

// A word longer than may move whole is cut at the edge, the rest goes on
// the next row.
func TestSegmentsLongWord(t *testing.T) {
	require.Equal(t,
		"    xxxx1xxxx2xxx\n    .x3xxxx4xxxx5\n    .xxxx6xxxx7xx\n    .xx8xxxx9xxx$",
		drawn(helix, "    xxxx1xxxx2xxxx3xxxx4xxxx5xxxx6xxxx7xxxx8xxxx9xxx"))
	// a long word after a short one: the short one stays, the long is cut after it
	require.Equal(t,
		"    xxxx1xxxx \n    .2xxxx3xxxx4x\n    .xxx5xxxx6xxx\n    .x7xxxx8xxxx9\n    .xxx$",
		drawn(helix, "    xxxx1xxxx 2xxxx3xxxx4xxxx5xxxx6xxxx7xxxx8xxxx9xxx"))
}

// The segments cover the line exactly: no byte lost or twice, and every
// row but the last has something on it, so the cursor can always go there.
func TestSegmentsCover(t *testing.T) {
	for _, line := range []string{
		strings.Repeat("foo ", 30),
		strings.Repeat("é", 40),
		"\t\tfoo\tbar " + strings.Repeat("x", 60) + "\tend",
		strings.Repeat(" ", 40),
		strings.Repeat("x", 17),
		strings.Repeat("a.b(c) ", 20),
	} {
		segs := helix.Segments([]byte(line))
		at := 0
		for i, s := range segs {
			require.Equal(t, at, s.Start, "no gap before row %d of %q", i, line)
			if i < len(segs)-1 {
				require.Greater(t, s.End, s.Start, "row %d of %q is empty", i, line)
			}
			at = s.End
		}
		require.Equal(t, len(line), at, line)
	}
}

// A tab's width depends on where it falls on the row, indent included: the
// tab of the indent is 4 columns, and kept on the wrapped rows as 4 blanks.
func TestSegmentsTabs(t *testing.T) {
	require.Equal(t,
		"\tfoo1 foo2 \n    .foo3 foo4 \n    .foo5 foo6 $",
		drawn(helix, "\tfoo1 foo2 foo3 foo4 foo5 foo6 "))
	// two tabs, 8 columns, are more than 2/5 of the width: not kept
	require.Equal(t,
		"\t\tfoo1 foo2\n. foo3 foo4 foo5 \n.foo6 $",
		drawn(helix, "\t\tfoo1 foo2 foo3 foo4 foo5 foo6 "),
		"the space after foo2 is a word of its own: foo2 would need it to be cut")
}
