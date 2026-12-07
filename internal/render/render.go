package render

import (
	"fmt"
	"strconv"
	"unicode/utf8"

	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/layout"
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

// Windows are the text area's windows when it is cut in more than one: the
// layout, which window has the cursor, and what to show in the others
// (the active one is the buf, top and sel Draw is given).
type Windows struct {
	Tree   *layout.Tree
	Active int
	Others map[int]Pane
}

// Pane is what a window that doesn't have the cursor shows: its text and
// the statusline's items. Spans, Folds, Path, Lang and Modified of Status
// are all it reads.
type Pane struct {
	Buf    *text.Buffer
	Top    int
	Sel    text.Selection
	Status Status
}

// Area is the part of scr the windows share: under the bufferline when
// it shows, right of the file tree if open, above the command line. Each
// window's last row is its statusline.
func Area(scr tcell.Screen, bufferline, tree bool) layout.Rect {
	width, height := scr.Size()
	if bufferline {
		height--
	}
	return areaOf(width, height, tree)
}

func areaOf(width, height int, tree bool) layout.Rect {
	left := 0
	if tree {
		left = treeWidth(width) + 1
	}
	return layout.Rect{X: left, W: max(width-left, 0), H: max(height-1, 0)}
}

// region is the part of a screen a window is drawn in: its (0, 0) is the
// window's corner, and what falls outside it is dropped.
type region struct {
	tcell.Screen
	x, y, w, h int
}

func (r *region) SetContent(x, y int, c rune, comb []rune, st tcell.Style) {
	if x < 0 || y < 0 || x >= r.w || y >= r.h {
		return
	}
	r.Screen.SetContent(r.x+x, r.y+y, c, comb, st)
}

func (r *region) Size() (int, int) { return r.w, r.h }

// pane is one window to draw: the active one has the cursor, mode and
// everything that hangs off it, the others only their text.
type pane struct {
	buf    *text.Buffer
	top    int
	sel    text.Selection
	st     Status
	m      mode.Mode
	active bool
	left   int // columns before the gutter: the file tree's, when it is not outside the window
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

	active := pane{buf: buf, top: top, sel: sel, st: st, m: m, active: true}
	if w := st.Windows; w != nil && w.Tree.Len() > 1 {
		// the windows share the area right of the tree
		_, shown := scr.Size()
		area := areaOf(width, shown, st.Tree != nil)
		for id, r := range w.Tree.Rects(area) {
			win := &region{scr, r.X, r.Y, r.W, r.H}
			if id == w.Active {
				drawPane(win, &u, active)
				continue
			}
			if o, ok := w.Others[id]; ok && o.Buf != nil {
				inactive := newUI(th)
				drawPane(win, &inactive, pane{buf: o.Buf, top: o.Top, sel: o.Sel, st: o.Status, m: mode.Normal})
			}
		}
		for _, sep := range w.Tree.Separators(area) {
			for y := sep.Y; y < sep.Y+sep.H; y++ {
				scr.SetContent(sep.X, y, '│', nil, u.window)
			}
		}
	} else {
		// one window: all of the screen but the command line; the gutter
		// starts after the tree
		active.left = left
		drawPane(&region{scr, 0, 0, width, height + 1}, &u, active)
	}
	drawCommandLine(scr, &u, height+1, st, m)
	if st.Complete != nil && m == mode.Command {
		drawComplete(scr, &u, st.Complete, width, height)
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

// drawPane paints one window into scr, whose last row is its statusline.
func drawPane(scr tcell.Screen, u *ui, p pane) {
	buf, top, sel, st, m, left := p.buf, p.top, p.sel, p.st, p.m, p.left
	cells := newCells(buf, sel)
	cursor := cells.cursors[cells.primary]
	cursorLineNumber, _ := buf.LineOf(cursor)
	if !p.active {
		// no cursor here: the eye is in the other window
		cells.cursors = nil
	}

	// calculate space required for lines numbers
	numLinesWidth := len(strconv.Itoa(buf.LineCount()))

	width, rows := scr.Size()
	// the last row is the statusline
	height := max(rows-1, 0)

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
		if n == cursorLineNumber && p.active {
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
				shift += drawHint(scr, u, h, textLeft+x+shift, y, width, lineBase)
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
			style := cellStyle(off, cells, lineBase.Patch(u.scope(st.Spans.Scope(off))).Patch(u.scope(st.occurrenceScope(off))).Patch(u.scope(st.diagScope(off))).Patch(u.scope(tags[0])).Patch(u.scope(tags[1])), u)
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
		scr.SetContent(x+textLeft, y, ' ', nil, cellStyle(lineStart+len(line), cells, lineBase, u))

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
	if !p.active {
		drawInactiveStatusline(scr, u, height, st)
		if row < height {
			scr.SetContent(left+signWidth, row, '~', nil, u.linenr)
		}
		return
	}
	drawDiagnostics(scr, u, st, cursor, width, height)
	if row < height {
		scr.SetContent(left+signWidth, row, '~', nil, u.linenr)
	}

	// line:col, 1-based like Helix; col counts runes, a tab is one
	_, lineOff := buf.LineOf(cursor)
	col := utf8.RuneCount(buf.Slice(cursor-lineOff, cursor)) + 1
	drawStatusline(scr, u, height, st, m, fmt.Sprintf("%d:%d", cursorLineNumber+1, col))
	if st.Signature != nil {
		drawSignature(scr, u, st.Signature, cursorY, left+signWidth+numLinesWidth, width)
	}
	if len(st.Hover) > 0 {
		drawHover(scr, u, st.Hover, st.HoverTop, cursorY, left+signWidth+numLinesWidth, width, height)
	}
	if st.Menu != nil && m == mode.Insert {
		drawMenu(scr, u, st.Menu, textLeft+cursorX, cursorY, width, height)
	}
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
