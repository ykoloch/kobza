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
	saved   int // the buffer's Version as of the last load or write
	mode    mode.Mode
	pending rune    // a prefix key waiting for its second key, like 'g'; 0 if none
	height  int     // text rows on screen as of the last frame
	cmdline string  // typed after ':', the colon not included
	msg     message // the footer's bottom row until the next key
}

// message is a line for the footer's bottom row: a result or an error.
type message struct {
	text string
	err  bool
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
			Path:     a.path,
			Branch:   vcs.Branch(filepath.Dir(a.path)),
			Lang:     lang.Detect(a.path),
			Modified: a.modified(),

			Cmdline: a.cmdline,
			Message: a.msg.text,
			IsError: a.msg.err,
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

// modified reports unsaved changes: the buffer moved past the last save.
func (a *App) modified() bool {
	return a.buf.Version() != a.saved
}
