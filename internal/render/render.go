package render

import (
	"github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/text"
)

func Draw(scr tcell.Screen, buf *text.Buffer) {
	_, height := scr.Size()
	var x, y int

	for _, r := range buf.String() {
		if r == '\n' {
			x = 0
			y++
			// skip '\n' itself, continue to the start of the next line
			continue
		}
		if y >= height {
			return
		}

		scr.SetContent(x, y, r, nil, tcell.StyleDefault)
		x++
	}
}
