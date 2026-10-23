package render

import (
	"github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/text"
)

const (
	tabWidth  = 4 // todo: config
	signWidth = 1
)

func Draw(scr tcell.Screen, buf *text.Buffer) {
	scr.Clear()
	_, height := scr.Size()

	row := 0
	for n, line := range buf.Lines(0) {
		if n >= height {
			break
		}
		row = n + 1

		// each line starts at 0
		x := 0

		for _, r := range string(line) {
			if r == '\t' {
				x = (x/tabWidth + 1) * tabWidth
				continue
			}
			scr.SetContent(x+signWidth, n, r, nil, tcell.StyleDefault)
			x++
		}
	}
	if row < height {
		scr.SetContent(signWidth, row, '~', nil, tcell.StyleDefault)
	}
}
