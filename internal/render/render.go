package render

import (
	"fmt"
	"strconv"

	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/view"
)

const (
	signWidth    = 1
	footerHeight = 2
)

// cellStyle is the style of the cell at offset off: the cursor wins over
// the selection, which wins over base, the line's own style.
func cellStyle(off int, sel text.Range, cursor int, base tcell.Style) tcell.Style {
	switch {
	case off == cursor:
		return cursorStyle
	case off >= sel.From() && off < sel.To():
		return selectionStyle
	}
	return base
}

func Draw(scr tcell.Screen, buf *text.Buffer, top int, sel text.Range) {
	cursor := sel.Cursor(buf)
	cursorLineNumber, _ := buf.LineOf(cursor)

	// calculate space required for lines numbers
	numLinesWidth := len(strconv.Itoa(buf.LineCount()))

	// the screen column where text starts with an empty separator
	textLeft := signWidth + numLinesWidth + 1

	// Fill, not Clear: Clear paints StyleDefault, the terminal's own background
	scr.Fill(' ', baseStyle)
	width, height := scr.Size()

	row := 0
	for n, line := range buf.Lines(top) {
		y := n - top
		if y >= height {
			break
		}
		row = y + 1

		// the cursor's line gets a solid gutter (sign, number, separator)
		// and a band across the text area up to the right edge
		gutterStyle, lineBase := lineNrStyle, baseStyle
		if n == cursorLineNumber {
			gutterStyle, lineBase = lineNrSelStyle, cursorlineStyle
			for x := range textLeft {
				scr.SetContent(x, y, ' ', nil, gutterStyle)
			}
			for x := textLeft; x < width; x++ {
				scr.SetContent(x, y, ' ', nil, lineBase)
			}
		}

		// draw lines numbers
		num := fmt.Sprintf("%*d", numLinesWidth, n+1)
		for i, c := range num {
			scr.SetContent(signWidth+i, y, c, nil, gutterStyle)
		}

		// each line starts at 0
		x := 0

		lineStart := buf.Offset(n, 0)

		for lineOff, r := range string(line) {
			style := cellStyle(lineStart+lineOff, sel, cursor, lineBase)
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

		// '\n' or the end of the buffer: no rune there, but a selected or
		// cursor cell still goes right after the text
		if style := cellStyle(lineStart+len(line), sel, cursor, lineBase); style != baseStyle {
			scr.SetContent(x+textLeft, y, ' ', nil, style)
		}
	}
	if row < height {
		scr.SetContent(signWidth, row, '~', nil, lineNrStyle)
	}

	// we don't use terminal cursor
	scr.HideCursor()
}
