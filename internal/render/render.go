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

var (
	selectionStyle = tcell.StyleDefault.Background(tcell.Color103)
	cursorStyle    = tcell.StyleDefault.Reverse(true)
)

func Draw(scr tcell.Screen, buf *text.Buffer, top int, sel text.Range) {
	cursor := sel.Cursor(buf)
	// calculate space required for lines numbers
	numLinesWidth := len(strconv.Itoa(buf.LineCount()))

	// the screen column where text starts with an empty separator
	textLeft := signWidth + numLinesWidth + 1

	scr.Clear()
	_, height := scr.Size()

	// the cursor's column is found while drawing its line
	cLine, cOff := buf.LineOf(cursor)
	cursorX := 0

	row := 0
	for n, line := range buf.Lines(top) {
		y := n - top
		if y >= height {
			break
		}
		row = y + 1

		// draw lines numbers
		num := fmt.Sprintf("%*d", numLinesWidth, n+1)
		for i, c := range num {
			scr.SetContent(signWidth+i, y, c, nil, tcell.StyleDefault)
		}

		// each line starts at 0
		x := 0

		lineStart := buf.Offset(n, 0)

		for lineOff, r := range string(line) {
			// before advancing: on a tab the cursor sits at its first cell
			if n == cLine && lineOff == cOff {
				cursorX = x
			}
			bufOff := lineOff + lineStart
			style := tcell.StyleDefault
			// a tab is layout, not a glyph: RuneEnd already moved x past it
			if r != '\t' {
				if bufOff >= sel.From() && bufOff < sel.To() {
					style = selectionStyle
				}
				if bufOff == cursor {
					style = cursorStyle
				}
				scr.SetContent(x+textLeft, y, r, nil, style)
			}
			x = view.RuneEnd(r, x)
		}
		// on '\n' or at the end of the buffer: no rune there, take the final x
		if n == cLine && cOff == len(line) {
			cursorX = x
			scr.SetContent(x+textLeft, y, ' ', nil, cursorStyle)
		}
	}
	if row < height {
		scr.SetContent(signWidth, row, '~', nil, tcell.StyleDefault)
	}

	// the cursor line is on screen: Scroll keeps it there
	scr.ShowCursor(textLeft+cursorX, cLine-top)
}
