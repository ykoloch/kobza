package render

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// newScreen returns an in-memory screen of the given size: no terminal needed.
func newScreen(t *testing.T, w, h int) tcell.SimulationScreen {
	t.Helper()
	scr := tcell.NewSimulationScreen("UTF-8")
	require.NoError(t, scr.Init())
	scr.SetSize(w, h)
	t.Cleanup(scr.Fini)
	return scr
}

// rows reads the screen back as one string per row, trailing blanks trimmed.
// Reading starts at column `from`, so text tests can skip the gutter.
func rows(scr tcell.Screen, from int) []string {
	w, h := scr.Size()
	out := make([]string, h)
	for y := range h {
		var sb strings.Builder
		for x := from; x < w; x++ {
			r, _, _, _ := scr.GetContent(x, y)
			sb.WriteRune(r)
		}
		out[y] = strings.TrimRight(sb.String(), " ")
	}
	return out
}

// textCol is where text starts in TestDraw: every buffer there has fewer than
// 10 lines, so the numbers column is 1 wide -> sign + 1 digit + space.
const textCol = signWidth + 1 + 1

func TestDraw(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    []string
	}{
		{"empty buffer", "", []string{"", "", ""}},
		{"lines start at column 0", "ab\ncd", []string{"ab", "cd", ""}},
		{"empty line", "a\n\nb", []string{"a", "", "b"}},
		{"cyrillic is one cell per rune", "привет", []string{"привет", "", ""}},
		{"clipped at bottom edge", "a\nb\nc\nd", []string{"a", "b", "c"}},
		// tabs: tab width 4, a tab jumps to the NEXT multiple of 4
		{"tab at line start", "\tx", []string{"    x", "", ""}},
		{"tab mid stop", "ab\tc", []string{"ab  c", "", ""}},
		{"tab exactly on stop", "abcd\te", []string{"abcd    e", "", ""}},
		{"two tabs", "\t\tx", []string{"        x", "", ""}},
		{"tab does not leak to next line", "\tx\ny", []string{"    x", "y", ""}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, 20, 3)
			Draw(scr, text.New([]byte(c.content)), 0)
			require.Equal(t, c.want, rows(scr, textCol))
		})
	}
}

// Each frame is drawn from scratch: cells from the previous frame that the
// new one doesn't cover must not survive.
func TestDrawClearsPreviousFrame(t *testing.T) {
	scr := newScreen(t, 20, 3)
	Draw(scr, text.New([]byte("hello\nworld")), 0)
	Draw(scr, text.New([]byte("hi")), 0)
	require.Equal(t, []string{"hi", "", ""}, rows(scr, textCol))
}

// Whole rows, gutter included: [sign][numbers][space][text].
// Numbers are 1-based and right-aligned to the widest one; a single "~"
// marks the row right after the last line, in the numbers column.
func TestDrawGutter(t *testing.T) {
	cases := []struct {
		name    string
		content string
		height  int
		want    []string
	}{
		{"empty buffer", "", 3, []string{" 1", " ~", ""}},
		{"numbers and tilde", "a\nb", 4, []string{" 1 a", " 2 b", " ~", ""}},
		{"no tilde when the end is off screen", "a\nb\nc\nd", 3, []string{" 1 a", " 2 b", " 3 c"}},
		{"tilde on the last screen row", "a\nb", 3, []string{" 1 a", " 2 b", " ~"}},
		{
			"numbers right-aligned to the widest", "a\nb\nc\nd\ne\nf\ng\nh\ni\nj", 12,
			[]string{
				"  1 a", "  2 b", "  3 c", "  4 d", "  5 e",
				"  6 f", "  7 g", "  8 h", "  9 i", " 10 j",
				" ~", "",
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, 20, c.height)
			Draw(scr, text.New([]byte(c.content)), 0)
			require.Equal(t, c.want, rows(scr, 0))
		})
	}
}

// The terminal cursor lands on the cell of the cursor's byte offset.
// ASCII only for now: here one byte is one cell, so the column in bytes
// equals the column on screen. Tabs and multi-byte runes come next.
func TestDrawCursor(t *testing.T) {
	cases := []struct {
		name    string
		content string
		cursor  int
		wantX   int
		wantY   int
	}{
		{"empty buffer", "", 0, textCol, 0},
		{"start of buffer", "abc", 0, textCol, 0},
		{"middle of a line", "abc", 1, textCol + 1, 0},
		// offset 3 is past the last byte: the cell right after the text
		{"end of buffer", "abc", 3, textCol + 3, 0},
		// offset 2 is the '\n' itself: it has no glyph, but the block
		// still sits on its cell, right after the last character
		{"on the newline", "ab\ncd", 2, textCol + 2, 0},
		// offset 3 is the first byte of line 1: column resets to 0
		{"start of second line", "ab\ncd", 3, textCol, 1},
		{"middle of second line", "ab\ncd", 4, textCol + 1, 1},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, 20, 3)
			Draw(scr, text.New([]byte(c.content)), c.cursor)
			x, y, visible := scr.GetCursor()
			require.True(t, visible)
			require.Equal(t, c.wantX, x, "x")
			require.Equal(t, c.wantY, y, "y")
		})
	}
}
