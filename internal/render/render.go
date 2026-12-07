package render

import (
	"fmt"
	"strconv"
	"unicode/utf8"

	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/theme"
	"github.com/ykoloch/kobza/internal/view"
)

const (
	signWidth    = 1
	footerHeight = 2
)

// cells is what Draw paints a frame's selection with: every range, the
// block cursor of each, and which of them is primary.
type cells struct {
	ranges  []text.Range
	cursors []int // each range's cursor offset, in step with ranges
	primary int   // index into both
}

func newCells(buf *text.Buffer, sel text.Selection) cells {
	c := cells{ranges: sel.Ranges(), primary: sel.PrimaryIndex()}
	for _, r := range c.ranges {
		c.cursors = append(c.cursors, r.Cursor(buf))
	}
	return c
}

// cellStyle is the style of the cell at offset off: the selection is laid
// over line, the line's own style, and the cursor over both. The primary
// range is drawn apart from the others.
func cellStyle(off int, c cells, line theme.Style, u *ui) tcell.Style {
	s := line
	for i, r := range c.ranges {
		if off >= r.From() && off < r.To() {
			sel := u.selection2
			if i == c.primary {
				sel = u.selection
			}
			shown := s.Patch(sel)
			// a theme whose selection is nearly the background's own (or
			// styles nothing here) would hide it: show it reversed
			if close(shown.Bg, s.Bg) && close(shown.Fg, s.Fg) && shown.Attrs == s.Attrs && shown.Underline == s.Underline {
				shown.Attrs ^= tcell.AttrReverse
			}
			s = shown
		}
	}
	for i, cur := range c.cursors {
		if off == cur {
			if i == c.primary {
				s = s.Patch(u.cursor)
			} else {
				s = s.Patch(u.cursor2)
			}
		}
	}
	return s.Tcell()
}

func Draw(scr tcell.Screen, buf *text.Buffer, top int, sel text.Selection, m mode.Mode, th *theme.Theme, st Status) {
	u := newUI(th)
	// insert recolors the cursor and the whole statusline; u is this
	// frame's own copy, so the swap ends with the frame
	if m == mode.Insert {
		u.cursor = u.cursorInsert
		u.cursor2 = u.cursor2Insert
		u.statusline = u.statuslineInsert
		u.modeNormal = u.statuslineInsert
		u.branch = u.statuslineInsert
	}
	if m == mode.Select {
		u.cursor = u.cursorSelect
		u.cursor2 = u.cursor2Select
	}
	// the bufferline takes the top row: all the rest is drawn one row down
	if len(st.Tabs) > 1 {
		real := scr
		scr = &shifted{Screen: scr}
		defer drawBufferline(real, &u, st.Tabs)
	}
	cells := newCells(buf, sel)
	cursor := cells.cursors[cells.primary]
	cursorLineNumber, _ := buf.LineOf(cursor)

	// calculate space required for lines numbers
	numLinesWidth := len(strconv.Itoa(buf.LineCount()))

	// Fill, not Clear: Clear paints StyleDefault, the terminal's own background
	scr.Fill(' ', u.base.Tcell())
	width, _ := scr.Size()
	height := TextHeight(scr)

	// the file tree takes the left side, the gutter starts right after it
	left := 0
	if st.Tree != nil {
		w := treeWidth(width)
		drawTree(scr, &u, st.Tree, st.TreeFocus, rect{0, 0, w, height})
		left = w + 1
	}

	// the screen column where text starts with an empty separator
	textLeft := left + signWidth + numLinesWidth + 1

	row, cursorY, cursorX := 0, 0, 0
	for vr := range view.Rows(buf, st.Folds, top) {
		y := row
		if y >= height {
			break
		}
		n, line, lineStart := vr.Line, vr.Content, vr.Start
		row++

		// the cursor's line gets a solid gutter (sign, number, separator)
		// and a band across the text area up to the right edge
		gutterStyle, lineBase := u.linenr, u.base
		if n == cursorLineNumber {
			cursorY = y
			gutterStyle, lineBase = u.linenrSel, u.cursorline
			for x := left; x < textLeft; x++ {
				scr.SetContent(x, y, ' ', nil, gutterStyle)
			}
			for x := textLeft; x < width; x++ {
				scr.SetContent(x, y, ' ', nil, lineBase.Tcell())
			}
		}

		if sev, ok := st.Signs[n]; ok {
			scr.SetContent(left, y, signGlyph(sev), nil, u.sign(sev, gutterStyle))
		}

		// draw lines numbers
		num := fmt.Sprintf("%*d", numLinesWidth, n+1)
		for i, c := range num {
			scr.SetContent(left+signWidth+i, y, c, nil, gutterStyle)
		}

		// inlay hints push the text after them to the right
		x, shift := 0, 0
		hint := func(off int) {
			for _, h := range st.Hints[off] {
				shift += drawHint(scr, &u, h, textLeft+x+shift, y, width, lineBase)
			}
		}
		for c := range view.Cells(line) {
			off := lineStart + c.Off
			x = c.X
			hint(off)
			if off == cursor {
				cursorX = c.X + shift
			}
			tags := st.diagTagScopes(off)
			style := cellStyle(off, cells, lineBase.Patch(u.scope(st.Spans.Scope(off))).Patch(u.scope(st.occurrenceScope(off))).Patch(u.scope(st.diagScope(off))).Patch(u.scope(tags[0])).Patch(u.scope(tags[1])), &u)
			if c.Rune == '\t' {
				// a tab is layout, not a glyph: spaces across its whole span
				for cx := c.X; cx < c.End; cx++ {
					scr.SetContent(cx+shift+textLeft, y, ' ', nil, style)
				}
			} else {
				scr.SetContent(c.X+shift+textLeft, y, c.Rune, nil, style)
			}
			x = c.End
		}
		hint(lineStart + len(line))

		// '\n' or the end of the buffer: no rune there, but its cell right
		// after the text still shows the cursor or the selection
		if lineStart+len(line) == cursor {
			cursorX = x + shift
		}
		x += shift
		scr.SetContent(x+textLeft, y, ' ', nil, cellStyle(lineStart+len(line), cells, lineBase, &u))

		// a folded line says how much is behind it
		if vr.Folded > 0 {
			label := fmt.Sprintf(" ⋯ %d lines ", vr.Folded+1)
			fx := x + 2
			for _, r := range label {
				if fx+textLeft < width {
					scr.SetContent(fx+textLeft, y, r, nil, u.inactive)
				}
				fx++
			}
		}
	}
	drawDiagnostics(scr, &u, st, cursor, width, height)
	if row < height {
		scr.SetContent(left+signWidth, row, '~', nil, u.linenr)
	}

	// line:col, 1-based like Helix; col counts runes, a tab is one
	_, lineOff := buf.LineOf(cursor)
	col := utf8.RuneCount(buf.Slice(cursor-lineOff, cursor)) + 1
	drawStatusline(scr, &u, height, st, m, fmt.Sprintf("%d:%d", cursorLineNumber+1, col))
	drawCommandLine(scr, &u, height+1, st, m)
	if st.Signature != nil {
		drawSignature(scr, &u, st.Signature, cursorY, left+signWidth+numLinesWidth, width)
	}
	if len(st.Hover) > 0 {
		drawHover(scr, &u, st.Hover, st.HoverTop, cursorY, left+signWidth+numLinesWidth, width, height)
	}
	if st.Complete != nil && m == mode.Command {
		drawComplete(scr, &u, st.Complete, width, height)
	}
	if st.Menu != nil && m == mode.Insert {
		drawMenu(scr, &u, st.Menu, textLeft+cursorX, cursorY, width, height)
	}
	if st.Picker != nil {
		drawPicker(scr, &u, st.Picker, height)
	}
	if st.Info != nil {
		drawInfo(scr, &u, st.Info, height)
	}

	// we don't use terminal cursor
	scr.HideCursor()
}

// TextHeight is how many screen rows the text gets: all but the footer's,
// never negative on a screen too short for the footer.
func TextHeight(scr tcell.Screen) int {
	_, height := scr.Size()
	return max(0, height-footerHeight)
}

// signGlyph is the gutter mark of a severity: a dot for an error, a
// triangle for a warning, a diamond for info, a ring for a hint.
func signGlyph(sev int) rune {
	return [...]rune{'●', '●', '▲', '◆', '○'}[min(max(sev, 0), 4)]
}

// close reports whether two colors can't be told apart on a screen: equal,
// or true colors a few shades apart. Palette colors are only equal or not.
func close(a, b tcell.Color) bool {
	if a == b {
		return true
	}
	if !a.IsRGB() || !b.IsRGB() {
		return false
	}
	r1, g1, b1 := a.RGB()
	r2, g2, b2 := b.RGB()
	return abs(r1-r2)+abs(g1-g2)+abs(b1-b2) < 30
}

func abs(n int32) int32 {
	if n < 0 {
		return -n
	}
	return n
}

// drawHint paints an inlay hint at column x of row y in the theme's hint
// style, padding included, and says how many columns it took.
func drawHint(scr tcell.Screen, u *ui, h Hint, x, y, width int, line theme.Style) int {
	text := h.Text
	if h.PadLeft {
		text = " " + text
	}
	if h.PadRight {
		text += " "
	}
	scope := "ui.virtual.inlay-hint"
	style := line.Patch(u.scope(scope))
	switch h.Kind {
	case 1:
		style = style.Patch(u.scope(scope + ".type"))
	case 2:
		style = style.Patch(u.scope(scope + ".parameter"))
	}
	n := 0
	for _, r := range text {
		if x+n < width {
			scr.SetContent(x+n, y, r, nil, style.Tcell())
		}
		n++
	}
	return n
}

// occurrenceScope is the theme scope that marks off if it is one of the
// symbol's other places.
func (st Status) occurrenceScope(off int) string {
	for _, o := range st.Occurrences {
		if off >= o[0] && off < o[1] {
			return "ui.highlight"
		}
	}
	return ""
}
