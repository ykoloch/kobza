package render

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/vcs"
	"github.com/ykoloch/kobza/internal/view"
)

// A 20 column screen with 3 for the gutter leaves the 17 columns of Helix's
// own wrap tests: a word of 3 moves whole, 4 columns of indent are kept.
var wrapOn = view.Wrap{On: true, MaxWrap: 3, MaxIndent: 4, Indicator: ".."}

func cursorAt(off int) text.Selection { return text.Single(text.Range{Anchor: off, Head: off}) }

// A long line takes several rows: the first has its number, the others the
// indicator after the line's indent instead, and the rest of the lines go
// down the screen.
func TestDrawWrap(t *testing.T) {
	scr := newScreen(t, 20, 6)
	buf := text.New([]byte("a\n    " + strings.Repeat("foo ", 7) + "\nb"))
	Draw(scr, buf, 0, text.Single(text.Range{}), mode.Normal, ao, Status{Wrap: wrapOn})
	require.Equal(t, []string{
		" 1 a",
		" 2     foo foo foo",
		"       ..foo foo",
		"       ..foo foo",
		" 3 b",
		" ~",
	}, rows(scr, 0))
}

// Off, long lines are clipped at the edge, as they always were.
func TestDrawNoWrap(t *testing.T) {
	scr := newScreen(t, 20, 3)
	buf := text.New([]byte(strings.Repeat("foo ", 7)))
	Draw(scr, buf, 0, text.Single(text.Range{}), mode.Normal, ao, Status{})
	require.Equal(t, []string{" 1 foo foo foo foo f", " ~", ""}, rows(scr, 0))
}

// The screen can start in the middle of a line: its rest is drawn from the
// row it is scrolled to, with no number on the first row.
func TestDrawWrapTopSub(t *testing.T) {
	scr := newScreen(t, 20, 4)
	buf := text.New([]byte("a\n" + strings.Repeat("foo ", 10) + "\nb"))
	Draw(scr, buf, 1, text.Single(text.Range{Anchor: 2, Head: 2}), mode.Normal, ao, Status{Wrap: wrapOn, TopSub: 1})
	require.Equal(t, []string{
		"   ..foo foo foo",
		"   ..foo foo foo",
		" 3 b",
		" ~",
	}, rows(scr, 0))
}

// The cursor is drawn on the wrapped row its offset falls on; the cell after
// a line's last rune, where the cursor goes at the line's end, on its last row.
func TestDrawWrapCursor(t *testing.T) {
	line := strings.Repeat("foo ", 10) // rows of 4, 3 and 3 words
	buf := text.New([]byte(line))
	cases := []struct {
		name  string
		off   int
		x, y  int // the cell, text area's origin at (3, 0)
		glyph rune
	}{
		{"the first rune", 0, 0, 0, 'f'},
		{"the last of the first row", 15, 15, 0, ' '},
		{"the first of the second row, after the indicator", 16, 2, 1, 'f'},
		{"further in the second row", 20, 6, 1, 'f'},
		{"after the text, on the last row", len(line), 2 + 12, 2, ' '},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, 20, 4)
			Draw(scr, buf, 0, cursorAt(c.off), mode.Normal, ao, Status{Wrap: wrapOn})
			for y := range 3 {
				for x := range 17 {
					_, style, _ := scr.Get(3+x, y)
					isCursor := x == c.x && y == c.y
					if isCursor {
						require.Equal(t, c.glyph, runeAt(scr, 3+x, y))
					}
					// the cursor line's band is under all of it: only the cursor differs
					require.Equal(t, isCursor, style == cursorStyle, "cell %d,%d", x, y)
				}
			}
		})
	}
}

// Every row of the cursor's line has the cursor line's band, the gutter's
// number of the first row aside.
func TestDrawWrapCursorLineBand(t *testing.T) {
	scr := newScreen(t, 20, 4)
	buf := text.New([]byte("a\n" + strings.Repeat("foo ", 10)))
	Draw(scr, buf, 0, cursorAt(2), mode.Normal, ao, Status{Wrap: wrapOn})
	for y := 1; y <= 3; y++ {
		_, style, _ := scr.Get(19, y)
		require.Equal(t, cursorlineStyle, style, "row %d", y)
	}
	_, style, _ := scr.Get(19, 0)
	require.Equal(t, baseStyle, style, "the other line")
}

// A wrapped row has no sign and no change bar of its own: they are the
// line's, on its first row.
func TestDrawWrapGutterMarksFirstRowOnly(t *testing.T) {
	scr := newScreen(t, 20, 4)
	buf := text.New([]byte(strings.Repeat("foo ", 10)))
	Draw(scr, buf, 0, text.Single(text.Range{}), mode.Normal, ao, Status{
		Wrap:  wrapOn,
		Signs: map[int]int{0: 1},
		Git:   map[int]vcs.Kind{0: vcs.Added},
	})
	require.Equal(t, '●', runeAt(scr, 0, 0))
	require.Equal(t, '▍', runeAt(scr, 2, 0))
	for y := 1; y <= 2; y++ {
		require.Equal(t, ' ', runeAt(scr, 0, y), "no sign on row %d", y)
		require.Equal(t, ' ', runeAt(scr, 2, y), "no bar on row %d", y)
	}
}

// The results of a project search are a table: the places in one column,
// the lines after them, whatever the length of each place.
func TestDrawPickerColumnsAlign(t *testing.T) {
	scr := newScreen(t, 60, 8)
	p := picker.NewDynamic(nil)
	p.Columns = true
	p.Append([]string{
		"a.go:1" + picker.ColSep + "first",
		"internal/long/path.go:120" + picker.ColSep + "second",
		"b.go:33" + picker.ColSep + "third",
	})
	Draw(scr, text.New(nil), 0, text.Single(text.Range{}), mode.Normal, ao, Status{Picker: p})

	var starts []int
	for _, row := range rows(scr, 0) {
		for _, word := range []string{"first", "second", "third"} {
			if i := strings.Index(row, word); i >= 0 {
				starts = append(starts, utf8.RuneCountInString(row[:i]))
			}
		}
	}
	require.Len(t, starts, 3, "all three rows are drawn")
	require.Equal(t, starts[0], starts[1])
	require.Equal(t, starts[1], starts[2])
}
