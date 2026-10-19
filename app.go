package main

import (
	"log"

	tcell "github.com/gdamore/tcell/v2"
)

type App struct {
	scr tcell.Screen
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
}

func (a *App) Run() {
	for {
		a.scr.Show()

		ev := a.scr.PollEvent()
		switch ev := ev.(type) {
		case *tcell.EventKey:
			if ev.Rune() == 'q' {
				return
			}
		case nil:
			return
		}
	}
}
