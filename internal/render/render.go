package render

import (
	"github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/text"
)

const (
	// todo: config
	tabWidth    = 4
	gutterWidth = 1
)

func Draw(scr tcell.Screen, buf *text.Buffer) {
	scr.Clear()
	_, height := scr.Size()
	var x, y int

	for _, r := range buf.String() {
		if r == '\n' {
			x = 0
			y++
			// skip '\n' itself, continue to the start of the next line
			continue
		}

		if r == '\t' {
			x = (x/tabWidth + 1) * tabWidth
			continue
		}

		if y >= height {
			return
		}

		scr.SetContent(x+gutterWidth, y, r, nil, tcell.StyleDefault)
		x++
	}
}
