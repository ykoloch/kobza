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

// cellStyle is the style of the cell at offset off: the selection is laid
// over line, the line's own style, and the cursor over both.
func cellStyle(off int, sel text.Range, cursor int, line theme.Style, u *ui) tcell.Style {
	s := line
	if off >= sel.From() && off < sel.To() {
		s = s.Patch(u.selection)
	}
	if off == cursor {
		s = s.Patch(u.cursor)
	}
	return s.Tcell()
}

func Draw(scr tcell.Screen, buf *text.Buffer, top int, sel text.Range, m mode.Mode, th *theme.Theme, st Status) {
	u := newUI(th)
	// insert recolors the cursor and the whole statusline; u is this
	// frame's own copy, so the swap ends with the frame
	if m == mode.Insert {
		u.cursor = u.cursorInsert
		u.statusline = u.statuslineInsert
		u.modeNormal = u.statuslineInsert
		u.branch = u.statuslineInsert
	}
	cursor := sel.Cursor(buf)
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

	row := 0
	for n, line := range buf.Lines(top) {
		y := n - top
		if y >= height {
			break
		}
		row = y + 1

		// the cursor's line gets a solid gutter (sign, number, separator)
		// and a band across the text area up to the right edge
		gutterStyle, lineBase := u.linenr, u.base
		if n == cursorLineNumber {
			gutterStyle, lineBase = u.linenrSel, u.cursorline
			for x := left; x < textLeft; x++ {
				scr.SetContent(x, y, ' ', nil, gutterStyle)
			}
			for x := textLeft; x < width; x++ {
				scr.SetContent(x, y, ' ', nil, lineBase.Tcell())
			}
		}

		// draw lines numbers
		num := fmt.Sprintf("%*d", numLinesWidth, n+1)
		for i, c := range num {
			scr.SetContent(left+signWidth+i, y, c, nil, gutterStyle)
		}

		// each line starts at 0
		x := 0

		lineStart := buf.Offset(n, 0)

		for lineOff, r := range string(line) {
			style := cellStyle(lineStart+lineOff, sel, cursor, lineBase, &u)
			end := view.RuneEnd(r, x)
			if r == '\t' {
				// a tab is layout, not a glyph: spaces across its whole span
				for cx := x; cx < end; cx++ {
					scr.SetContent(cx+textLeft, y, ' ', nil, style)
				}
			} else {
				scr.SetContent(x+textLeft, y, r, nil, style)
			}
			x = end
		}

		// '\n' or the end of the buffer: no rune there, but its cell right
		// after the text still shows the cursor or the selection
		scr.SetContent(x+textLeft, y, ' ', nil, cellStyle(lineStart+len(line), sel, cursor, lineBase, &u))
	}
	if row < height {
		scr.SetContent(left+signWidth, row, '~', nil, u.linenr)
	}

	// line:col, 1-based like Helix; col counts runes, a tab is one
	_, lineOff := buf.LineOf(cursor)
	col := utf8.RuneCount(buf.Slice(cursor-lineOff, cursor)) + 1
	drawStatusline(scr, &u, height, st, m, fmt.Sprintf("%d:%d", cursorLineNumber+1, col))
	drawCommandLine(scr, &u, height+1, st, m)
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
