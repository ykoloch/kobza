package main

import (
	"log"
	"path/filepath"

	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/lang"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/render"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/theme"
	"github.com/ykoloch/kobza/internal/vcs"
	"github.com/ykoloch/kobza/internal/view"
)

type App struct {
	scr     tcell.Screen
	buf     *text.Buffer
	theme   *theme.Theme
	sel     text.Range
	top     int
	count   int // zero means "not typed in"
	path    string
	mode    mode.Mode
	pending rune // a prefix key waiting for its second key, like 'g'; 0 if none
	height  int  // text rows on screen as of the last frame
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

	// hard-coded until the theme comes from config
	if a.theme, err = theme.Load("ao"); err != nil {
		log.Fatal(err)
	}
}

func (a *App) Run() {
	for {
		a.height = render.TextHeight(a.scr)
		cursorLine, _ := a.buf.LineOf(a.sel.Cursor(a.buf))
		a.top = view.Scroll(a.top, a.height, cursorLine)
		// read every frame: a checkout in another pane shows on the next key
		st := render.Status{
			Path:   a.path,
			Branch: vcs.Branch(filepath.Dir(a.path)),
			Lang:   lang.Detect(a.path),
		}
		render.Draw(a.scr, a.buf, a.top, a.sel, a.mode, a.theme, st)
		a.scr.Show()

		ev := a.scr.PollEvent()
		switch ev := ev.(type) {
		case *tcell.EventKey:
			if a.handleKey(ev) {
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
