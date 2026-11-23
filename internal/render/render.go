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
	selectionStyle = tcell.StyleDefault.Background(tcell.ColorDarkRed)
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
			bufOff := lineOff + lineStart
			style := tcell.StyleDefault
			if bufOff >= sel.From() && bufOff < sel.To() {
				style = selectionStyle
			}
			if bufOff == cursor {
				style = cursorStyle
			}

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

		// on '\n' or at the end of the buffer: no rune there, the cursor
		// cell goes right after the text
		if lineStart+len(line) == cursor {
			scr.SetContent(x+textLeft, y, ' ', nil, cursorStyle)
		}
	}
	if row < height {
		scr.SetContent(signWidth, row, '~', nil, tcell.StyleDefault)
	}

	// we don't use terminal cursor
	scr.HideCursor()
}
