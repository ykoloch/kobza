package main

import (
	"github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/motion"
)

func (a *App) handleKey(ev *tcell.EventKey) (quit bool) {
	switch ev.Rune() {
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
