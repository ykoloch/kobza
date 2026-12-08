package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/highlight"
	"github.com/ykoloch/kobza/internal/lang"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/theme"
	"github.com/ykoloch/kobza/internal/vcs"
	"github.com/ykoloch/kobza/internal/view"
)

// Tests draw with the bundled ao theme and compare cells to its styles.
var (
	ao = mustLoad("ao")
	u  = newUI(ao)

	baseStyle       = u.base.Tcell()
	cursorlineStyle = u.cursorline.Tcell()
	lineNrStyle     = u.linenr
	lineNrSelStyle  = u.linenrSel
	statuslineStyle = u.statusline
	modeNormalStyle = u.modeNormal
	statusInsStyle  = u.statuslineInsert
	branchStyle     = u.branch
	// ao's cursor sets fg and bg, its selection only bg: on any line,
	// under any selection, they come out the same as over base
	selectionStyle = u.base.Patch(u.selection).Tcell()
	cursorStyle    = u.base.Patch(u.cursor).Tcell()
	cursorInsStyle = u.base.Patch(u.cursorInsert).Tcell()
)

func mustLoad(name string) *theme.Theme {
	th, err := theme.Load(name)
	if err != nil {
		panic(err)
	}
	return th
}

// newScreen returns an in-memory screen, no terminal needed, whose text
// area is w by h: the footer's rows come on top of h.
func newScreen(t *testing.T, w, h int) tcell.SimulationScreen {
	t.Helper()
	scr := tcell.NewSimulationScreen("UTF-8")
	require.NoError(t, scr.Init())
	scr.SetSize(w, h+footerHeight)
	t.Cleanup(scr.Fini)
	return scr
}

// rows reads the text area back as one string per row, trailing blanks
// trimmed. Reading starts at column `from`, so text tests can skip the gutter.
func rows(scr tcell.Screen, from int) []string {
	w, _ := scr.Size()
	h := TextHeight(scr)
	out := make([]string, h)
	for y := range h {
		var sb strings.Builder
		for x := from; x < w; x++ {
			r := runeAt(scr, x, y)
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
			Draw(scr, text.New([]byte(c.content)), 0, text.Single(text.Range{}), mode.Normal, ao, Status{})
			require.Equal(t, c.want, rows(scr, textCol))
		})
	}
}

// Each frame is drawn from scratch: cells from the previous frame that the
// new one doesn't cover must not survive.
func TestDrawClearsPreviousFrame(t *testing.T) {
	scr := newScreen(t, 20, 3)
	Draw(scr, text.New([]byte("hello\nworld")), 0, text.Single(text.Range{}), mode.Normal, ao, Status{})
	Draw(scr, text.New([]byte("hi")), 0, text.Single(text.Range{}), mode.Normal, ao, Status{})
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
			Draw(scr, text.New([]byte(c.content)), 0, text.Single(text.Range{}), mode.Normal, ao, Status{})
			require.Equal(t, c.want, rows(scr, 0))
		})
	}
}

// The cursor cell lands on the cell of the cursor's offset.
// Bytes map to screen cells: a tab spans up to TabWidth cells and a
// multi-byte rune takes one, so the line offset is not the column.
func TestDrawCursor(t *testing.T) {
	cases := []struct {
		name    string
		content string
		cursor  int
		wantX   int
		wantY   int
		wantW   int
	}{
		{"empty buffer", "", 0, textCol, 0, 1},
		{"start of buffer", "abc", 0, textCol, 0, 1},
		{"middle of a line", "abc", 1, textCol + 1, 0, 1},
		// offset 3 is past the last byte: the cell right after the text
		{"end of buffer", "abc", 3, textCol + 3, 0, 1},
		// offset 2 is the '\n' itself: it has no glyph, but the block
		// still sits on its cell, right after the last character
		{"on the newline", "ab\ncd", 2, textCol + 2, 0, 1},
		// offset 3 is the first byte of line 1: column resets to 0
		{"start of second line", "ab\ncd", 3, textCol, 1, 1},
		{"middle of second line", "ab\ncd", 4, textCol + 1, 1, 1},
		// tabs: on a tab the cursor covers its whole span (like Helix),
		// past a tab it sits after it
		{"on a tab at line start", "\tx", 0, textCol, 0, 4},
		{"after a tab", "\tx", 1, textCol + 4, 0, 1},
		{"on a tab mid stop", "ab\tc", 2, textCol + 2, 0, 2},
		{"after a tab mid stop", "ab\tc", 3, textCol + 4, 0, 1},
		{"end of line after a tab", "a\t", 2, textCol + 4, 0, 1},
		// cyrillic: 2 bytes per rune but 1 cell; line offset 2 is the 2nd rune
		{"cyrillic second rune", "привет", 2, textCol + 1, 0, 1},
		{"cyrillic end of line", "привет", 12, textCol + 6, 0, 1},
		// both at once: "п" takes bytes 0-1 and cell 0, the tab spans cells 1-3
		{"tab after cyrillic", "п\tx", 3, textCol + 4, 0, 1},
		{"tab on second line", "ab\n\tx", 4, textCol + 4, 1, 1},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, 20, 3)
			Draw(scr, text.New([]byte(c.content)), 0, at(c.cursor), mode.Normal, ao, Status{})
			x, y, w := cursorCell(t, scr)
			require.Equal(t, c.wantX, x, "x")
			require.Equal(t, c.wantY, y, "y")
			require.Equal(t, c.wantW, w, "width")
		})
	}
}

// Scrolled: drawing starts at line top, which lands on screen row 0.
// Gutter numbers stay absolute (the line's number, not its row), and the
// "~" still marks the row right after the buffer's last line.
func TestDrawScrolled(t *testing.T) {
	const content = "a\nb\nc\nd\ne"
	cases := []struct {
		name string
		top  int
		want []string
	}{
		{"not scrolled", 0, []string{" 1 a", " 2 b", " 3 c"}},
		{"middle", 2, []string{" 3 c", " 4 d", " 5 e"}},
		{"end reaches the screen", 3, []string{" 4 d", " 5 e", " ~"}},
		{"last line on top", 4, []string{" 5 e", " ~", ""}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, 20, 3)
			Draw(scr, text.New([]byte(content)), c.top, text.Single(text.Range{}), mode.Normal, ao, Status{})
			require.Equal(t, c.want, rows(scr, 0))
		})
	}
}

// Scrolled, the cursor's row is its line minus top: 'd' (offset 6) is on
// line 3, drawn on row 1 when top is 2.
func TestDrawCursorScrolled(t *testing.T) {
	scr := newScreen(t, 20, 3)
	Draw(scr, text.New([]byte("a\nb\nc\nd\ne")), 2, at(6), mode.Normal, ao, Status{})
	x, y, _ := cursorCell(t, scr)
	require.Equal(t, textCol, x, "x")
	require.Equal(t, 1, y, "y")
}

// cursorCell finds the cursor: one run of cursorStyle cells on one row,
// wider than 1 only on a tab. The terminal's own cursor must stay hidden.
func cursorCell(t *testing.T, scr tcell.SimulationScreen) (x, y, width int) {
	t.Helper()
	_, _, visible := scr.GetCursor()
	require.False(t, visible, "terminal cursor")
	w, h := scr.Size()
	for cy := range h {
		for cx := range w {
			if _, style, _ := scr.Get(cx, cy); style == cursorStyle {
				if width == 0 {
					x, y = cx, cy
				}
				// rows are scanned in order: a second cursor breaks the run
				require.Equal(t, [2]int{x + width, y}, [2]int{cx, cy}, "cursor cells not one run")
				width++
			}
		}
	}
	require.NotZero(t, width, "no cursor cell")
	return x, y, width
}

// at is an empty selection at off: its cursor sits on off itself.
func at(off int) text.Selection { return text.Single(text.Range{Anchor: off, Head: off}) }

// Draw places the cursor via Range.Cursor: on a forward selection that's
// the last selected rune, not Head (which is one past it).
func TestDrawCursorFromSelection(t *testing.T) {
	cases := []struct {
		name  string
		sel   text.Range
		wantX int
	}{
		// "abc" with [0,2) selected: the block sits on 'b', not on 'c'
		{"forward", text.Range{Anchor: 0, Head: 2}, textCol + 1},
		// backward [2,0): Head is the cursor itself, on 'a'
		{"backward", text.Range{Anchor: 2, Head: 0}, textCol},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, 20, 3)
			Draw(scr, text.New([]byte("abc")), 0, text.Single(c.sel), mode.Normal, ao, Status{})
			x, _, _ := cursorCell(t, scr)
			require.Equal(t, c.wantX, x)
		})
	}
}

// marks reads the text area back as one string per row: '@' for the
// cursor cell, '#' for selectionStyle, '.' elsewhere, trailing dots trimmed.
func marks(scr tcell.Screen) []string {
	w, _ := scr.Size()
	h := TextHeight(scr)
	out := make([]string, h)
	for y := range h {
		var sb strings.Builder
		for x := textCol; x < w; x++ {
			_, style, _ := scr.Get(x, y)
			switch style {
			case cursorStyle:
				sb.WriteByte('@')
			case selectionStyle:
				sb.WriteByte('#')
			default:
				sb.WriteByte('.')
			}
		}
		out[y] = strings.TrimRight(sb.String(), ".")
	}
	return out
}

// Cells whose byte offset is in [From, To) get selectionStyle, the cursor's
// cell gets cursorStyle over it. Offsets are absolute: lineStart + lineOff.
func TestDrawSelection(t *testing.T) {
	cases := []struct {
		name    string
		content string
		top     int
		sel     text.Range
		want    []string
	}{
		{"empty selection is just the cursor", "abc", 0, text.Range{Anchor: 1, Head: 1}, []string{".@", "", ""}},
		// forward: the cursor is the last selected rune, Head is one past it
		{"forward", "hello world", 0, text.Range{Anchor: 0, Head: 5}, []string{"####@", "", ""}},
		// same span backward: only the cursor end moves
		{"backward", "hello world", 0, text.Range{Anchor: 5, Head: 0}, []string{"@####", "", ""}},
		// Head is exclusive: [6, 11) is "world", the space at 5 stays clear
		{"head is exclusive", "hello world", 0, text.Range{Anchor: 6, Head: 11}, []string{"......####@", "", ""}},
		// "cd" starts at offset 3: lineOff alone (0, 1) would paint "ab"
		{"second line uses absolute offsets", "ab\ncd", 0, text.Range{Anchor: 3, Head: 5}, []string{"", "#@", ""}},
		// the '\n' at 2 is selected: a cell after "ab" shows it
		{"spans lines", "ab\ncd", 0, text.Range{Anchor: 1, Head: 4}, []string{".##", "@", ""}},
		// "пр" is bytes 0-3 but cells 0-1: offsets select, cells display
		{"cyrillic", "привет", 0, text.Range{Anchor: 0, Head: 4}, []string{"#@", "", ""}},
		// scrolled to line 1: the selection follows its text, not the row
		{"scrolled", "ab\ncd\nef", 1, text.Range{Anchor: 3, Head: 5}, []string{"#@", "", ""}},
		// no rune under the cursor: a cursor cell is drawn right after the text
		{"cursor on the newline", "ab\ncd", 0, text.Range{Anchor: 2, Head: 2}, []string{"..@", "", ""}},
		{"cursor at end of buffer", "abc", 0, text.Range{Anchor: 3, Head: 3}, []string{"...@", "", ""}},
		{"cursor in empty buffer", "", 0, text.Range{}, []string{"@", "", ""}},
		// "ab\n" has an empty line 1: the end of the buffer is its start
		{"cursor after trailing newline", "ab\n", 0, text.Range{Anchor: 3, Head: 3}, []string{"", "@", ""}},
		// [0, 3) ends on the '\n': the cursor lands there, after "ab"
		// a tab paints every cell of its span, with the style of its offset
		{"cursor on a tab", "ab\tc", 0, text.Range{Anchor: 2, Head: 2}, []string{"..@@", "", ""}},
		{"selected tab has no hole", "ab\tc", 0, text.Range{Anchor: 2, Head: 4}, []string{"..##@", "", ""}},
		{"selection ending on a tab", "ab\tc", 0, text.Range{Anchor: 0, Head: 3}, []string{"##@@", "", ""}},
		// "a\nb\nc" fully selected: both '\n' cells painted, no gaps between lines
		{"newlines inside a selection", "a\nb\nc", 0, text.Range{Anchor: 0, Head: 5}, []string{"##", "##", "@"}},
		// an empty line's only cell is its '\n'
		{"selected empty line", "a\n\nb", 0, text.Range{Anchor: 0, Head: 4}, []string{"##", "#", "@"}},
		// EOF is never inside [From, To): To <= Len, the end is exclusive
		{"end of buffer is not selected", "ab\ncd", 0, text.Range{Anchor: 5, Head: 3}, []string{"", "@#", ""}},
		{"selection ending on the newline", "ab\ncd", 0, text.Range{Anchor: 0, Head: 3}, []string{"##@", "", ""}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, 20, 3)
			Draw(scr, text.New([]byte(c.content)), c.top, text.Single(c.sel), mode.Normal, ao, Status{})
			require.Equal(t, c.want, marks(scr))
		})
	}
}

// Every cell carries the editor background: Clear fills with baseStyle, so
// even cells past the text aren't the terminal's own. Numbers use lineNrStyle.
// The cursor sits on line 1 ('d'), so row 0 shows the plain, unselected styles.
func TestDrawTheme(t *testing.T) {
	scr := newScreen(t, 20, 3)
	Draw(scr, text.New([]byte("ab\ncd")), 0, at(4), mode.Normal, ao, Status{})
	style := func(x, y int) tcell.Style { _, s, _ := scr.Get(x, y); return s }

	require.Equal(t, baseStyle, style(textCol, 0), "text")
	require.Equal(t, baseStyle, style(19, 0), "past the text")
	require.Equal(t, baseStyle, style(5, 2), "below the buffer")
	require.Equal(t, lineNrStyle, style(signWidth, 0), "line number")
	require.Equal(t, lineNrStyle, style(signWidth, 2), "the ~ row")
}

// The cursor's row gets the selected gutter: every gutter cell (sign,
// number, separator) in lineNrSelStyle; other rows keep lineNrStyle.
// The row is the cursor's line minus top, like the cursor cell itself.
func TestDrawGutterSelected(t *testing.T) {
	cases := []struct {
		name    string
		content string
		top     int
		cursor  int
		wantRow int
	}{
		{"first line", "a\nb\nc", 0, 0, 0},
		// offset 2 is 'b', the start of line 1
		{"second line", "a\nb\nc", 0, 2, 1},
		// on the '\n' the cursor is still on its line, not the next one
		{"cursor on the newline", "a\nb\nc", 0, 1, 0},
		// "ab\n": the end of the buffer is the empty last line
		{"empty last line", "ab\n", 0, 3, 1},
		// 'd' (offset 6) is line 3, drawn on row 1 when top is 2
		{"scrolled", "a\nb\nc\nd\ne", 2, 6, 1},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, 20, 3)
			Draw(scr, text.New([]byte(c.content)), c.top, at(c.cursor), mode.Normal, ao, Status{})
			for y := range TextHeight(scr) {
				_, num, _ := scr.Get(signWidth, y)
				if y == c.wantRow {
					for x := range textCol {
						_, style, _ := scr.Get(x, y)
						require.Equal(t, lineNrSelStyle, style, "row %d col %d", y, x)
					}
					continue
				}
				require.NotEqual(t, lineNrSelStyle, num, "row %d is not the cursor's", y)
			}
		})
	}
}

// rowMarks reads one row's text area as marks, untrimmed so the right
// edge counts: '@' cursor, '#' selection, '-' cursor line, '.' base.
func rowMarks(scr tcell.Screen, y int) string {
	w, _ := scr.Size()
	var sb strings.Builder
	for x := textCol; x < w; x++ {
		_, style, _ := scr.Get(x, y)
		switch style {
		case cursorStyle:
			sb.WriteByte('@')
		case selectionStyle:
			sb.WriteByte('#')
		case cursorlineStyle:
			sb.WriteByte('-')
		case baseStyle:
			sb.WriteByte('.')
		default:
			sb.WriteByte('?')
		}
	}
	return sb.String()
}

// The cursor's line is a band in cursorlineStyle from the text start to
// the right edge; the cursor and selection still win over it, and other
// lines stay baseStyle. Screen is 10 wide: 7 text cells after the gutter.
func TestDrawCursorline(t *testing.T) {
	cases := []struct {
		name    string
		content string
		top     int
		sel     text.Selection
		want    []string
	}{
		// 'e' (offset 5) is on line 1: only row 1 is a band
		{"band on the cursor's line", "abc\ndef", 0, at(5), []string{".......", "-@-----", "......."}},
		// the band goes past the text to the edge, not just under "abc"
		{"band reaches the right edge", "abc", 0, at(0), []string{"@------", ".......", "......."}},
		// an empty line has no text at all: still a full band
		{"empty line", "a\n\nb", 0, at(2), []string{".......", "@------", "......."}},
		// selection and cursor are drawn over the band
		{"selection wins over the band", "abcd", 0, text.Single(text.Range{Anchor: 0, Head: 3}), []string{"##@----", ".......", "......."}},
		// a selection running onto another line doesn't drag the band there:
		// [0,4) puts the cursor on 'c' (3), so row 0 stays base past the '\n'
		{"selection on other lines", "ab\ncd", 0, text.Single(text.Range{Anchor: 0, Head: 4}), []string{"###....", "@------", "......."}},
		// a tab's cells are band, not holes
		{"tab on the cursor line", "\tx", 0, at(1), []string{"----@--", ".......", "......."}},
		// scrolled: the band follows the line, not the screen row
		{"scrolled", "a\nb\nc\nd", 2, at(6), []string{".......", "@------", "......."}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, 10, 3)
			Draw(scr, text.New([]byte(c.content)), c.top, c.sel, mode.Normal, ao, Status{})
			got := make([]string, 3)
			for y := range got {
				got[y] = rowMarks(scr, y)
			}
			require.Equal(t, c.want, got)
		})
	}
}

// Layers patch, not replace: a selection that sets only bg keeps the fg
// of the line under it. ao can't show it (its band sets only bg too), so
// here the cursor line also sets its own fg.
func TestDrawLayers(t *testing.T) {
	th, err := theme.Parse([]byte(`
"ui.background" = { bg = "#000001" }
"ui.text" = "#000002"
"ui.cursorline.primary" = { fg = "#000003", bg = "#000004" }
"ui.selection.primary" = { bg = "#505005" }
"ui.cursor.primary" = { modifiers = ["reversed"] }
`))
	require.NoError(t, err)
	hex := tcell.NewHexColor

	scr := newScreen(t, 10, 2)
	// "ab\ncd", [3,5) selects "cd" on line 1; the cursor sits on 'd'
	Draw(scr, text.New([]byte("ab\ncd")), 0, text.Single(text.Range{Anchor: 3, Head: 5}), mode.Normal, th, Status{})
	style := func(x, y int) tcell.Style { _, s, _ := scr.Get(x, y); return s }

	plain := tcell.StyleDefault.Foreground(hex(2)).Background(hex(1))
	band := tcell.StyleDefault.Foreground(hex(3)).Background(hex(4))
	require.Equal(t, plain, style(textCol, 0), "line 0: background + text")
	require.Equal(t, band, style(textCol+5, 1), "band past the text")
	// selection's bg over the band's fg
	require.Equal(t, band.Background(hex(0x505005)), style(textCol, 1), "selected 'c'")
	// the cursor only adds reversed: everything under it stays
	require.Equal(t, band.Background(hex(0x505005)).Reverse(true), style(textCol+1, 1), "cursor on 'd'")
}

// TextHeight is the screen minus the footer's rows, never negative: on a
// screen too short for the footer there's no room for text at all.
func TestTextHeight(t *testing.T) {
	cases := []struct {
		screen, want int
	}{
		{24, 24 - footerHeight},
		{footerHeight + 1, 1},
		{footerHeight, 0},
		{1, 0},
		{0, 0},
	}
	for _, c := range cases {
		scr := tcell.NewSimulationScreen("UTF-8")
		require.NoError(t, scr.Init())
		scr.SetSize(10, c.screen)
		require.Equal(t, c.want, TextHeight(scr), "screen %d", c.screen)
		scr.Fini()
	}
}

// Text stops above the footer: a buffer taller than the text area leaves
// the footer's rows to the footer, and so does the "~" row. The statusline
// has text of its own, so only the command line row is checked blank here;
// TestDrawStatusline guards the statusline row.
func TestDrawLeavesFooterAlone(t *testing.T) {
	cases := []struct {
		name    string
		content string
	}{
		// 5 lines on a 3-row text area: lines 4 and 5 must not spill down
		{"buffer taller than the area", "a\nb\nc\nd\ne"},
		// 3 lines fill the area: the "~" would land on the first footer row
		{"buffer exactly fills the area", "a\nb\nc"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, 20, 3)
			Draw(scr, text.New([]byte(c.content)), 0, at(0), mode.Normal, ao, Status{})
			w, h := scr.Size()
			for y := TextHeight(scr) + 1; y < h; y++ {
				for x := range w {
					r := runeAt(scr, x, y)
					require.Equal(t, ' ', r, "footer row %d col %d", y, x)
				}
			}
		})
	}
}

// The first footer row is the statusline: " NORMAL " at its left edge in
// ui.statusline.normal, the rest of its width in ui.statusline, whatever
// the buffer. The row under it (the future command line) stays plain base.
func TestDrawStatusline(t *testing.T) {
	cases := []struct {
		name    string
		content string
	}{
		{"empty buffer", ""},
		// taller than the text area: the text must not cover the bar
		{"buffer taller than the area", "a\nb\nc\nd\ne"},
	}
	const chip = " NORMAL "
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, 20, 3)
			Draw(scr, text.New([]byte(c.content)), 0, at(0), mode.Normal, ao, Status{})
			w, _ := scr.Size()
			status := TextHeight(scr)

			require.Equal(t, chip, rowText(scr, status)[:len(chip)], "mode label")
			for x := range w {
				_, style, _ := scr.Get(x, status)
				want := statuslineStyle
				if x < len(chip) {
					want = modeNormalStyle
				}
				require.Equal(t, want, style, "statusline col %d", x)
				_, style, _ = scr.Get(x, status+1)
				require.Equal(t, baseStyle, style, "command line col %d", x)
			}
		})
	}
}

// rowText reads screen row y edge to edge, blanks kept.
func rowText(scr tcell.Screen, y int) string {
	w, _ := scr.Size()
	var sb strings.Builder
	for x := range w {
		r := runeAt(scr, x, y)
		sb.WriteRune(r)
	}
	return sb.String()
}

// After the mode chip comes the file name, padded by a blank on each side
// like Helix's: the path as typed, or "[scratch]" when there's none.
// Columns count runes, not bytes: a Cyrillic name leaves no holes.
func TestDrawStatuslineFile(t *testing.T) {
	cases := []struct {
		name string
		path string
		want string
	}{
		{"file", "main.go", " NORMAL  main.go "},
		{"path as typed", "internal/text/buffer.go", " NORMAL  internal/text/buffer.go "},
		{"no file is scratch", "", " NORMAL  [scratch] "},
		// "привет" is 12 bytes but 6 cells: the trailing blank sits right after
		{"cyrillic name", "привет.go", " NORMAL  привет.go "},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, 40, 3)
			Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Path: c.path})
			row := rowText(scr, TextHeight(scr))
			require.Equal(t, c.want, string([]rune(row)[:len([]rune(c.want))]))

			// the name and its blanks are plain statusline, not the chip
			_, style, _ := scr.Get(len(" NORMAL "), TextHeight(scr))
			require.Equal(t, statuslineStyle, style)
		})
	}
}

// The chip names the current mode: a glance at the bar tells whether keys
// are commands or text.
func TestDrawStatuslineMode(t *testing.T) {
	cases := []struct {
		m    mode.Mode
		want string
	}{
		{mode.Normal, " NORMAL "},
		{mode.Insert, " INSERT "},
	}
	for _, c := range cases {
		t.Run(c.want, func(t *testing.T) {
			scr := newScreen(t, 20, 3)
			Draw(scr, text.New(nil), 0, at(0), c.m, ao, Status{})
			row := rowText(scr, TextHeight(scr))
			require.Equal(t, c.want, row[:len(c.want)])
		})
	}
}

// The block cursor takes the mode's color, like Helix: in ao insert is
// ruby_glow, normal is sky_blue. The cell itself stays where it was.
func TestDrawCursorMode(t *testing.T) {
	require.NotEqual(t, cursorStyle, cursorInsStyle, "ao tells them apart")

	cases := []struct {
		m    mode.Mode
		want tcell.Style
	}{
		{mode.Normal, cursorStyle},
		{mode.Insert, cursorInsStyle},
	}
	for _, c := range cases {
		t.Run(c.m.String(), func(t *testing.T) {
			scr := newScreen(t, 20, 3)
			// one line: the gutter is 3 wide, "b" at offset 1 is column 4
			Draw(scr, text.New([]byte("ab")), 0, at(1), c.m, ao, Status{})
			_, style, _ := scr.Get(4, 0)
			require.Equal(t, c.want, style)
		})
	}
}

// In insert the whole bar, chip included, turns ui.statusline.insert
// (blaze_orange in ao): seen from the corner of the eye, not read.
func TestDrawStatuslineInsert(t *testing.T) {
	require.NotEqual(t, statuslineStyle, statusInsStyle, "ao tells them apart")

	scr := newScreen(t, 20, 3)
	Draw(scr, text.New([]byte("ab")), 0, at(0), mode.Insert, ao, Status{Path: "main.go", Branch: "main"})
	w, _ := scr.Size()
	status := TextHeight(scr)
	for x := range w {
		_, style, _ := scr.Get(x, status)
		require.Equal(t, statusInsStyle, style, "statusline col %d", x)
		_, style, _ = scr.Get(x, status+1)
		require.Equal(t, baseStyle, style, "command line col %d", x)
	}
}

// The branch chip sits between the mode chip and the path, with the git
// glyph before the name; outside a repository there's no chip at all.
func TestDrawStatuslineBranch(t *testing.T) {
	scr := newScreen(t, 40, 3)
	Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Path: "main.go", Branch: "develop"})
	status := TextHeight(scr)

	const chip = " \ue0a0 develop "
	row := []rune(rowText(scr, status))
	start := len([]rune(" NORMAL "))
	end := start + len([]rune(chip))
	require.Equal(t, chip, string(row[start:end]), "branch chip")
	require.Equal(t, " main.go ", string(row[end:end+len(" main.go ")]), "path after it")
	for x := start; x < end; x++ {
		_, style, _ := scr.Get(x, status)
		require.Equal(t, branchStyle, style, "chip col %d", x)
	}
	require.NotEqual(t, statuslineStyle, branchStyle, "ao tells the chip from the bar")
}

// The language, icon and name, sits flush with the bar's right end, in the
// bar's own style; an unknown one leaves line:col at the end.
func TestDrawStatuslineLang(t *testing.T) {
	const w = 30
	scr := newScreen(t, w, 3)
	st := Status{Path: "main.go", Lang: lang.Lang{Name: "go", Icon: '\ue627'}}
	Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, st)
	status := TextHeight(scr)

	const label = " \ue627 go "
	row := []rune(rowText(scr, status))
	n := len([]rune(label))
	require.Equal(t, label, string(row[w-n:]), "at the right end")
	for x := w - n; x < w; x++ {
		_, style, _ := scr.Get(x, status)
		require.Equal(t, statuslineStyle, style, "col %d", x)
	}

	scr = newScreen(t, w, 3)
	Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Path: "LICENSE"})
	require.True(t, strings.HasSuffix(rowText(scr, status), " 1:1 "), "no language, line:col at the end")
}

// line:col sits right before the language: 1-based like Helix, the column
// counted in runes (ё is one, a tab is one), not bytes or cells.
func TestDrawStatuslinePos(t *testing.T) {
	cases := []struct {
		name    string
		content string
		cursor  int
		want    string
	}{
		{"start", "abc", 0, "1:1"},
		{"mid line", "abc", 2, "1:3"},
		{"second line", "ab\ncd", 4, "2:2"},
		// ё is 2 bytes: offset 4 is the 3rd rune
		{"cyrillic", "ёёx", 4, "1:3"},
		{"tab is one column", "\tx", 1, "1:2"},
		// past the last byte: the cell after the text
		{"at the end", "ab\n", 3, "2:1"},
	}
	const w = 40
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, w, 3)
			st := Status{Lang: lang.Lang{Name: "go", Icon: '\ue627'}}
			Draw(scr, text.New([]byte(c.content)), 0, at(c.cursor), mode.Normal, ao, st)
			row := rowText(scr, TextHeight(scr))
			require.True(t, strings.HasSuffix(row, " "+c.want+"  \ue627 go "), "row %q", row)
		})
	}
}

// "[+]" marks unsaved changes right after the path, scratch or not.
func TestDrawStatuslineModified(t *testing.T) {
	cases := []struct {
		name string
		st   Status
		want string
	}{
		{"clean", Status{Path: "main.go"}, " NORMAL  main.go  "},
		{"modified", Status{Path: "main.go", Modified: true}, " NORMAL  main.go [+] "},
		{"modified scratch", Status{Modified: true}, " NORMAL  [scratch] [+] "},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scr := newScreen(t, 40, 3)
			Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, c.st)
			row := []rune(rowText(scr, TextHeight(scr)))
			require.Equal(t, c.want, string(row[:len([]rune(c.want))]))
		})
	}
}

// The bottom row: in command mode ':' and the typed line with the cursor
// right after it; outside it the message, red if it's an error.
func TestDrawCommandLine(t *testing.T) {
	row := func(scr tcell.Screen) string {
		return strings.TrimRight(rowText(scr, TextHeight(scr)+1), " ")
	}
	style := func(scr tcell.Screen, x int) tcell.Style {
		_, s, _ := scr.Get(x, TextHeight(scr)+1)
		return s
	}

	scr := newScreen(t, 20, 3)
	Draw(scr, text.New(nil), 0, at(0), mode.Command, ao, Status{Cmdline: "wё", Message: "old"})
	require.Equal(t, ":wё", row(scr), "the message hides under the command line")
	require.Equal(t, baseStyle, style(scr, 0))
	require.Equal(t, u.base.Patch(u.cursor).Tcell(), style(scr, 3), "cursor after ё, in cells")

	Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Cmdline: "w", Message: "'a' written"})
	require.Equal(t, "'a' written", row(scr), "no command line outside command mode")
	require.Equal(t, baseStyle, style(scr, 0))

	Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Message: "bad", IsError: true})
	require.Equal(t, "bad", row(scr))
	require.Equal(t, u.errMsg, style(scr, 0))
	require.NotEqual(t, baseStyle, u.errMsg, "the theme's error has its own color")
}

// The hint box sits at the bottom right, right above the statusline,
// keys and descriptions in two columns, the title in the top border.
func TestDrawInfo(t *testing.T) {
	scr := newScreen(t, 30, 6)
	info := &Info{Title: "Space", Rows: [][2]string{{"f", "Open file"}, {"ab", "Other"}}}
	Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Info: info})

	// width: "ab" + 2 + "Open file" = 13, +4 border and margins = 17
	h := TextHeight(scr)
	tail := func(y int) string { return string([]rune(rowText(scr, y))[30-17:]) }
	require.Equal(t, "┌Space──────────┐", tail(h-4))
	require.Equal(t, "│ f   Open file │", tail(h-3))
	require.Equal(t, "│ ab  Other     │", tail(h-2))
	require.Equal(t, "└───────────────┘", tail(h-1))
	_, style, _ := scr.Get(30-17, h-1)
	require.Equal(t, u.popupInfo, style)
}

// The picker: border, the query with a cursor and matched/total at the
// right, a separator, then the matches; the selected one has " > " and
// the focus style, matched runes their own.
func TestDrawPicker(t *testing.T) {
	// 40 wide: 36 picker cells, under minPreviewWidth, so no preview
	scr := newScreen(t, 40, 10)
	p := picker.New(".", []string{"main.go", "app.go", "x"})
	p.Type('a')
	Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Picker: p})

	// 90% of 10 rows is 9, centered: top at 0; 36 wide from column 2
	row := func(y int) string { return strings.TrimRight(string([]rune(rowText(scr, y))[2:38]), " ") }
	require.Equal(t, "┌──────────────────────────────────┐", row(0))
	require.Equal(t, "│ a                            2/3 │", row(1))
	require.Equal(t, "│──────────────────────────────────│", row(2))
	// app.go first: a opens a segment; main.go's a is mid-word
	require.Equal(t, "│ > app.go                         │", row(3))
	require.Equal(t, "│   main.go                        │", row(4))

	style := func(x, y int) tcell.Style { _, s, _ := scr.Get(x, y); return s }
	require.Equal(t, u.base.Patch(u.cursor).Tcell(), style(5, 1), "query cursor")
	require.Equal(t, u.separator, style(4, 2))
	require.Equal(t, u.focusMatch, style(6, 3), "app's a, selected")
	require.Equal(t, u.focus, style(7, 3), "app's p, selected")
	require.Equal(t, u.match, style(7, 4), "main's a")
	require.Equal(t, baseStyle, style(6, 4), "main's m")
}

// Wide enough, the picker splits in half: the right box shows the
// selected file's head, tabs laid out, or the note in its place.
func TestDrawPickerPreview(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n\tx\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "b"), []byte{0}, 0o644))

	scr := newScreen(t, 100, 10)
	p := picker.New(dir, []string{"a.go", "b"})
	Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Picker: p})

	// 90 wide from column 5: the list is 45, the preview box starts at 50;
	// its text one blank in from the border, at 52
	cells := func(y int) string { return strings.TrimRight(string([]rune(rowText(scr, y))[52:94]), " ") }
	require.Equal(t, "package a", cells(1))
	require.Equal(t, "    x", cells(2), "a tab is 4 cells")

	p.Move(1)
	Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Picker: p})
	require.Equal(t, "<binary file>", cells(1))
}

// A folder in the explorer, ending in "/", takes ui.text.directory unless
// selected; in a folder's preview its subfolders do too. ao has no such
// scope (a folder looks like text, as in Helix), so a tiny theme sets it.
func TestDrawPickerDirs(t *testing.T) {
	th, err := theme.Parse([]byte(`"ui.text.directory" = "#00ff00"`))
	require.NoError(t, err)
	dir := tcell.StyleDefault.Foreground(tcell.NewHexColor(0x00ff00))

	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "a", "sub"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "a", "f.go"), nil, 0o644))

	scr := newScreen(t, 100, 10)
	p := picker.New(root, []string{"x.go", "a/"})
	p.Move(1) // a/ selected: focus wins, the preview lists a/
	Draw(scr, text.New(nil), 0, at(0), mode.Normal, th, Status{Picker: p})
	style := func(x, y int) tcell.Style { _, s, _ := scr.Get(x, y); return s }

	// list rows from y=3, text after " > " at column 5+1+3
	require.NotEqual(t, dir, style(9, 4), "selected: focus, not directory")
	p.Move(1)
	Draw(scr, text.New(nil), 0, at(0), mode.Normal, th, Status{Picker: p})
	require.Equal(t, dir, style(9, 4), "a/ unselected")
	require.NotEqual(t, dir, style(9, 3), "x.go, selected")

	p.Move(1)
	Draw(scr, text.New(nil), 0, at(0), mode.Normal, th, Status{Picker: p})
	// the preview's text starts at 52: sub/ then f.go
	require.Equal(t, dir, style(52, 1), "sub/ in the preview")
	require.NotEqual(t, dir, style(52, 2), "f.go in the preview")
}

// A list picker (the palette) has no preview: its box takes the whole
// popup, so the popup's middle on the top border is a plain border cell,
// where a file picker has its preview box's corner.
func TestDrawListPickerNoPreview(t *testing.T) {
	topMiddle := func(pk *picker.Picker) rune {
		scr := newScreen(t, 120, 30)
		Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Picker: pk})
		// the popup is 9/10 of 120 wide, centered; its top row is row 1
		x := (120-120*9/10)/2 + 120*9/10/2
		r := runeAt(scr, x, 1)
		return r
	}
	list := topMiddle(picker.NewList([]string{"yank  y  Yank"}))
	files := topMiddle(picker.New("", []string{"a.go"}))

	require.NotEqual(t, files, list)
}

// Syntax scopes paint the text: the style of a keyword's cell is the
// theme's style for its scope over the base, and plain text stays plain.
func TestDrawSyntax(t *testing.T) {
	h, ok := highlight.New("go")
	require.True(t, ok)
	defer h.Close()
	src := []byte("package p\n")
	spans := h.Highlight(src)
	scope := spans.Scope(0)
	require.NotEmpty(t, scope)

	scr := newScreen(t, 20, 3)
	Draw(scr, text.New(src), 0, at(10), mode.Normal, ao, Status{Spans: spans}) // cursor off line 0: no band

	u := newUI(ao)
	style := func(x int) any { _, s, _ := scr.Get(x, 0); return s }
	// the gutter is a sign, a digit and a blank: text starts at column 3
	require.Equal(t, u.base.Patch(ao.Get(scope)).Tcell(), style(3), "'p' of package")
	require.NotEqual(t, u.base.Tcell(), style(3))
}

// With two buffers the first row is the bufferline and the text moves one
// row down; with one there is no bufferline.
func TestBufferline(t *testing.T) {
	row := func(scr tcell.SimulationScreen, y int) string {
		w, _ := scr.Size()
		s := ""
		for x := range w {
			r := runeAt(scr, x, y)
			s += string(r)
		}
		return s
	}
	tabs := []Tab{{Name: "a.go"}, {Name: "b.go", Modified: true, Active: true}}

	scr := newScreen(t, 30, 6)
	Draw(scr, text.New([]byte("hello")), 0, at(0), mode.Normal, ao, Status{Tabs: tabs})
	require.Contains(t, row(scr, 0), " a.go  b.go [+] ")
	require.Contains(t, row(scr, 1), "hello")

	scr = newScreen(t, 30, 6)
	Draw(scr, text.New([]byte("hello")), 0, at(0), mode.Normal, ao, Status{Tabs: tabs[:1]})
	require.Contains(t, row(scr, 0), "hello")
}

// A diagnostic is underlined by the theme's diagnostic style for its
// severity, over its bytes only; the worst severity wins where they overlap.
func TestDrawDiagnostics(t *testing.T) {
	scr := newScreen(t, 20, 4)
	Draw(scr, text.New([]byte("abcdef\nx")), 0, at(8), mode.Normal, ao, Status{Diags: []Diag{
		{Start: 1, End: 3, Severity: 2},
		{Start: 2, End: 4, Severity: 1},
	}})
	u := newUI(ao)
	style := func(x int) tcell.Style { _, s, _ := scr.Get(x, 0); return s }
	// text starts at column 3: a at 3, b at 4 ...
	require.Equal(t, u.base.Tcell(), style(3), "a: no diagnostic")
	require.Equal(t, u.base.Patch(ao.Get("diagnostic.warning")).Tcell(), style(4), "b: warning only")
	require.Equal(t, u.base.Patch(ao.Get("diagnostic.error")).Tcell(), style(5), "c: both, the error wins")
	require.Equal(t, u.base.Patch(ao.Get("diagnostic.error")).Tcell(), style(6), "d")
	require.Equal(t, u.base.Tcell(), style(7), "e")
}

// The statusline names the scope the cursor is in after the path.
func TestStatuslineScope(t *testing.T) {
	scr := newScreen(t, 60, 4)
	Draw(scr, text.New([]byte("x")), 0, at(0), mode.Normal, ao, Status{Path: "a.go", Scope: "T › F"})
	_, h := scr.Size()
	row := ""
	for x := range 60 {
		r := runeAt(scr, x, h-2)
		row += string(r)
	}
	require.Contains(t, row, "a.go  › T › F")
}

// A picker with a header shows it under the separator, the matches after.
func TestPickerHeader(t *testing.T) {
	scr := newScreen(t, 100, 20)
	p := picker.NewList([]string{"function  main"})
	p.Header = "kind      name"
	Draw(scr, text.New(nil), 0, at(0), mode.Normal, ao, Status{Picker: p})
	found := map[string]int{}
	for y := range 20 {
		row := rowText(scr, y)
		if strings.Contains(row, "kind      name") {
			found["header"] = y
		}
		if strings.Contains(row, "function  main") {
			found["item"] = y
		}
	}
	require.Equal(t, found["header"]+1, found["item"])
}

// The completion popup sits right above the statusline, one row per
// candidate, the chosen one in the selected style.
func TestDrawComplete(t *testing.T) {
	scr := newScreen(t, 40, 12)
	c := &Complete{Items: []CompleteItem{{"write", "Write it"}, {"quit", "Close"}}, Index: 1}
	Draw(scr, text.New(nil), 0, at(0), mode.Command, ao, Status{Complete: c})
	_, h := scr.Size()
	status := h - 2
	require.Contains(t, rowText(scr, status-2), "write")
	require.Contains(t, rowText(scr, status-2), "Write it")
	require.Contains(t, rowText(scr, status-1), "quit")
	_, normal, _ := scr.Get(1, status-2)
	_, chosen, _ := scr.Get(1, status-1)
	require.NotEqual(t, normal, chosen)
}

// Every bundled theme gives the cursor block a style that shows: one that
// styles no cursor at all (Helix leaves that to the terminal's cursor) gets
// reversed colors, so the block differs from the text beside it.
func TestEveryThemeShowsCursor(t *testing.T) {
	for _, name := range theme.Names() {
		th, err := theme.Load(name)
		require.NoError(t, err, name)
		scr := newScreen(t, 20, 6)
		// the cursor on the 'b' of the second line; the first has the cursor line's band
		Draw(scr, text.New([]byte("abc\nabc\n")), 0, text.Single(text.Range{Anchor: 5, Head: 5}), mode.Normal, th, Status{})
		_, cur, _ := scr.Get(4, 1)
		_, beside, _ := scr.Get(5, 1)
		require.NotEqual(t, beside, cur, "cursor is visible in %s", name)
	}
}

// A theme whose selection color is the cursor line's own would hide it:
// the cell is shown reversed instead. A clearly different one is as it is.
func TestSelectionNeverInvisible(t *testing.T) {
	line := theme.Style{Fg: tcell.NewRGBColor(200, 200, 200), Bg: tcell.NewRGBColor(40, 40, 40)}
	u := ui{
		selection:  theme.Style{Bg: tcell.NewRGBColor(45, 45, 45)},
		selection2: theme.Style{Bg: tcell.NewRGBColor(120, 40, 40)},
	}
	one := cells{ranges: []text.Range{{Anchor: 0, Head: 2}}, cursors: []int{1}, primary: 0}
	got := cellStyle(0, one, line, &u)
	_, _, attrs := got.Decompose()
	require.NotZero(t, attrs&tcell.AttrReverse, "nearly the line's color: reversed")

	two := cells{ranges: []text.Range{{Anchor: 0, Head: 2}, {Anchor: 5, Head: 7}}, cursors: []int{1, 6}, primary: 0}
	got = cellStyle(5, two, line, &u)
	_, bg, attrs := got.Decompose()
	require.Equal(t, tcell.NewRGBColor(120, 40, 40), bg)
	require.Zero(t, attrs&tcell.AttrReverse)
}

// The completion menu hangs under the cursor, the word's start at its
// left edge, the chosen row in the selected style; at the bottom it opens
// above instead.
func TestDrawMenu(t *testing.T) {
	scr := newScreen(t, 40, 10)
	st := Status{Menu: &Complete{Items: []CompleteItem{{"Println", "func"}, {"Printf", "func"}}, Index: 1, Prefix: 2}}
	// "fmt.Pr" with the cursor at its end (offset 6)
	Draw(scr, text.New([]byte("fmt.Pr")), 0, text.Single(text.Range{Anchor: 6, Head: 6}), mode.Insert, ao, st)
	require.Contains(t, rowText(scr, 1), "Println")
	require.Contains(t, rowText(scr, 2), "Printf")
	// the word starts 2 columns before the cursor: its first rune and the
	// menu's text are in one column
	r0 := runeAt(scr, textCol+4, 0)
	r1 := runeAt(scr, textCol+4, 1)
	require.Equal(t, r0, r1, "menu text lines up with the word")
}

// A folded stretch shows as its first line with a note; the lines below
// it move up, and line numbers keep counting buffer lines.
func TestDrawFolds(t *testing.T) {
	scr := newScreen(t, 30, 8)
	f := &view.Folds{}
	f.Add(view.Fold{Start: 1, End: 3})
	buf := text.New([]byte("zero\none\ntwo\nthree\nfour\n"))
	Draw(scr, buf, 0, text.Single(text.Range{}), mode.Normal, ao, Status{Folds: f})
	require.Contains(t, rowText(scr, 0), "zero")
	require.Contains(t, rowText(scr, 1), "one")
	require.Contains(t, rowText(scr, 1), "3 lines")
	require.NotContains(t, rowText(scr, 2), "two")
	require.Contains(t, rowText(scr, 2), "four")
	require.Contains(t, rowText(scr, 2), "5", "its number is the buffer's")
}

// Unused code is faded and deprecated code struck out, as the language
// server tags it, whatever severity the diagnostic has.
func TestDrawDiagnosticTags(t *testing.T) {
	th, err := theme.Parse([]byte(`
"ui.background" = { bg = "#000001" }
"ui.text" = "#000002"
"diagnostic.unnecessary" = { modifiers = ["dim"] }
"diagnostic.deprecated" = { modifiers = ["crossed_out"] }
`))
	require.NoError(t, err)
	scr := newScreen(t, 20, 4)
	st := Status{Diags: []Diag{
		{Start: 0, End: 3, Severity: 4, Tags: []int{1}},
		{Start: 4, End: 7, Severity: 2, Tags: []int{2}},
	}}
	Draw(scr, text.New([]byte("abc def ghi\n")), 0, text.Single(text.Range{Anchor: 9, Head: 9}), mode.Normal, th, st)
	attrs := func(x int) tcell.AttrMask { _, s, _ := scr.Get(x, 0); _, _, a := s.Decompose(); return a }
	require.NotZero(t, attrs(textCol)&tcell.AttrDim, "abc faded")
	require.NotZero(t, attrs(textCol+4)&tcell.AttrStrikeThrough, "def struck")
	require.Zero(t, attrs(textCol+8)&(tcell.AttrDim|tcell.AttrStrikeThrough), "ghi plain")
}

// An inlay hint is text between the code's, in the theme's hint style: what
// follows it moves right, and the cursor with it.
func TestDrawInlayHints(t *testing.T) {
	th, err := theme.Parse([]byte(`
"ui.background" = { bg = "#000001" }
"ui.text" = "#000002"
"ui.virtual.inlay-hint" = { fg = "#000009" }
`))
	require.NoError(t, err)
	scr := newScreen(t, 30, 4)
	// "ab" with a type hint before 'b': "a" + " int" + "b"
	st := Status{Hints: map[int][]Hint{1: {{Text: "int", Kind: 1, PadLeft: true}}}}
	Draw(scr, text.New([]byte("ab\n")), 0, text.Single(text.Range{Anchor: 1, Head: 1}), mode.Normal, th, st)
	row := rowText(scr, 0)
	require.Contains(t, row, "a intb")
	_, hintStyle, _ := scr.Get(textCol+2, 0)
	fg, _, _ := hintStyle.Decompose()
	require.Equal(t, tcell.NewHexColor(9), fg, "the hint's own color")
	_, textStyle, _ := scr.Get(textCol, 0)
	fg, _, _ = textStyle.Decompose()
	require.Equal(t, tcell.NewHexColor(2), fg)
	// the cursor is on 'b', now at column 5
	_, cur, _ := scr.Get(textCol+5, 0)
	_, plain, _ := scr.Get(textCol+6, 0)
	require.NotEqual(t, plain, cur, "the cursor moved with its rune")
}

// runeAt is the first rune in the cell at (x, y).
func runeAt(scr tcell.Screen, x, y int) rune {
	s, _, _ := scr.Get(x, y)
	r, _ := utf8.DecodeRuneInString(s)
	return r
}

// Lines that differ from the last commit get a bar in the column after the
// line numbers: a bar for added and changed lines, a line over the line
// after a removal, in the theme's diff colors; others stay blank.
func TestDrawGitBars(t *testing.T) {
	scr := newScreen(t, 20, 6)
	th := mustLoad("ao") // diff.delta brown, diff.minus red
	buf := text.New([]byte("a\nb\nc\nd\n"))
	Draw(scr, buf, 0, text.Single(text.Range{}), mode.Normal, th, Status{
		Git: map[int]vcs.Kind{1: vcs.Modified, 2: vcs.Added, 3: vcs.Removed},
	})
	// one digit of line numbers: sign, number, then the bar
	const bar = 2
	require.Equal(t, ' ', runeAt(scr, bar, 0), "line 0 is as committed")
	require.Equal(t, '▍', runeAt(scr, bar, 1))
	require.Equal(t, '▍', runeAt(scr, bar, 2))
	require.Equal(t, '▔', runeAt(scr, bar, 3))

	fg := func(y int) tcell.Color {
		_, st, _ := scr.Get(bar, y)
		c, _, _ := st.Decompose()
		return c
	}
	require.Equal(t, th.Get("diff.delta").Fg, fg(1), "changed: diff.delta")
	require.Equal(t, th.Get("diff.minus").Fg, fg(3), "removed: diff.minus")
	require.NotEqual(t, fg(1), fg(3))

	// the text didn't move for the bar
	require.Equal(t, 'a', runeAt(scr, bar+1, 0))
}
