package main

import (
	"github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/motion"
)

// maxCount caps the count, like Helix: a held digit can't overflow it.
const maxCount = 100_000_000

func (a *App) handleKey(ev *tcell.EventKey) (quit bool) {
	// a digit starts or continues the count; a lone '0' doesn't start one
	key := ev.Rune()
	if key >= '0' && key <= '9' && !(key == '0' && a.count == 0) {
		next := a.count*10 + int(key-'0')
		if next > maxCount {
			return false
		}
		a.count = next
		return false
	}

	switch key {
	case 'q':
		return true
	case 'h':
		a.sel = motion.Left(a.buf, a.sel)
	case 'l':
		a.sel = motion.Right(a.buf, a.sel)
	case 'j':
		a.sel = motion.Down(a.buf, a.sel)
	case 'k':
		a.sel = motion.Up(a.buf, a.sel)
	case 'w':
		a.sel = motion.NextWordStart(a.buf, a.sel)
	case 'b':
		a.sel = motion.PrevWordStart(a.buf, a.sel)
	case 'e':
		a.sel = motion.NextWordEnd(a.buf, a.sel)
	}
	return false
}
