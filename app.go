package main

import (
	"log"

	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/render"
	"github.com/ykoloch/kobza/internal/text"
)

type App struct {
	scr tcell.Screen
	buf *text.Buffer
	sel text.Range
}

func (a *App) Init() {
	var err error
	a.scr, err = tcell.NewScreen()
	if err != nil {
		log.Fatal(err)
	}

	if err = a.scr.Init(); err != nil {
		log.Fatal(err)
	}

	a.scr.SetCursorStyle(tcell.CursorStyleSteadyBlock)
}

func (a *App) Run() {
	for {
		render.Draw(a.scr, a.buf, a.sel.Cursor())
		a.scr.Show()

		ev := a.scr.PollEvent()
		switch ev := ev.(type) {
		case *tcell.EventKey:
			if ev.Rune() == 'q' {
				return
			}
		case *tcell.EventResize:
			// N.B. - expensive, according to tcell docs
			a.scr.Sync()
		case nil:
			return
		}
	}
}
