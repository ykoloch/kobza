package render

import (
	"fmt"
	"strconv"

	"github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/text"
)

const (
	tabWidth     = 4 // todo: config
	signWidth    = 1
	footerHeight = 2
)

func Draw(scr tcell.Screen, buf *text.Buffer, cursor int) {
	// calculate space required for lines numbers
	numLinesWidth := len(strconv.Itoa(buf.LineCount()))

	// the screen column where text starts with an empty separator
	textLeft := signWidth + numLinesWidth + 1

	scr.Clear()
	_, height := scr.Size()

	row := 0
	for n, line := range buf.Lines(0) {
		if n >= height {
			break
		}
		row = n + 1

		// draw lines numbers
		num := fmt.Sprintf("%*d", numLinesWidth, n+1)
		for i, c := range num {
			scr.SetContent(signWidth+i, n, c, nil, tcell.StyleDefault)
		}

		// each line starts at 0
		x := 0

		for _, r := range string(line) {
			if r == '\t' {
				x = (x/tabWidth + 1) * tabWidth
				continue
			}
			scr.SetContent(x+textLeft, n, r, nil, tcell.StyleDefault)
			x++
		}
	}
	if row < height {
		scr.SetContent(signWidth, row, '~', nil, tcell.StyleDefault)
	}

	// set the cursor
	cRow, cCol := buf.Position(cursor)
	scr.ShowCursor(textLeft+cCol, cRow)
}
