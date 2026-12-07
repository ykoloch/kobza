package main

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"unicode/utf8"

	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/edit"
	"github.com/ykoloch/kobza/internal/history"
	"github.com/ykoloch/kobza/internal/lang"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/render"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/theme"
	"github.com/ykoloch/kobza/internal/tree"
	"github.com/ykoloch/kobza/internal/vcs"
	"github.com/ykoloch/kobza/internal/view"
)

type App struct {
	scr   tcell.Screen
	buf   *text.Buffer
	theme *theme.Theme
	sel   text.Range
	hist  history.History
	// the current Insert session already has its undo point
	insertSaved bool
	top         int
	count       int // zero means "not typed in"
	path        string
	saved       int // the buffer's Version as of the last load or write
	mode        mode.Mode
	pending     rune           // a prefix key waiting for its second key, like 'g'; 0 if none
	height      int            // text rows on screen as of the last frame
	cmdline     string         // typed after ':', the colon not included
	msg         message        // the footer's bottom row until the next key
	picker      *picker.Picker // open over the text; nil when closed

	// the file tree, kept while hidden so its open folders survive
	tree      *tree.Tree
	treeShown bool
	treeFocus bool // keys go to the tree, not the text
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
			Picker:  a.picker,
		}
		if a.pending == ' ' {
			st.Info = a.spaceMenu()
		}
		if a.treeShown {
			a.tree.Scroll(a.height)
			st.Tree, st.TreeFocus = a.tree, a.treeFocus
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

// open replaces the buffer with the file at path, a new one if it doesn't
// exist; it refuses while the current buffer has unsaved changes.
func (a *App) open(path string) {
	if a.modified() {
		a.msg = message{text: "unsaved changes: :w first, or :q! to quit", err: true}
		return
	}
	content, err := readFile(path)
	if err != nil {
		a.msg = message{text: err.Error(), err: true}
		return
	}
	a.buf = text.New(content)
	a.path = path
	a.saved = a.buf.Version()
	a.sel = text.Range{}
	a.hist = history.History{}
	a.insertSaved = false
	a.top = 0
	a.count, a.pending = 0, 0
}

// readFile reads path; a missing file is an empty new one, not an error.
func readFile(path string) ([]byte, error) {
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return content, err
}

// checkpoint records the state before an edit as one undo step.
func (a *App) checkpoint() {
	a.hist.Save(a.buf.Snapshot(), a.sel)
}

// checkpointInsert makes a whole Insert session one undo step: it saves
// before the session's first edit and is a no-op after that, so entering
// insert and leaving it untouched leaves no empty step.
func (a *App) checkpointInsert() {
	if a.insertSaved {
		return
	}
	a.checkpoint()
	a.insertSaved = true
}

func (a *App) undo() {
	if snap, sel, ok := a.hist.Undo(a.buf.Snapshot(), a.sel); ok {
		a.buf.Restore(snap)
		a.sel = sel
	}
}

func (a *App) redo() {
	if snap, sel, ok := a.hist.Redo(a.buf.Snapshot(), a.sel); ok {
		a.buf.Restore(snap)
		a.sel = sel
	}
}

// replace swaps the selection's runes for with as one undo step; with
// nothing under the cursor it leaves no step.
func (a *App) replace(with string) {
	if w := a.sel.MinWidth1(a.buf); w.From() == w.To() {
		return
	}
	a.checkpoint()
	a.sel = edit.Replace(a.buf, a.sel, with)
}

// reload swaps the buffer's content for the file on disk, like Helix's
// :reload: unsaved changes go without asking. It is an edit, so u brings
// them back, and the result counts as saved. No path: nothing to do.
func (a *App) reload() {
	if a.path == "" {
		return
	}
	content, err := os.ReadFile(a.path)
	if err != nil {
		a.msg = message{text: fmt.Sprintf("can't reload %s: %v", a.path, err), err: true}
		return
	}
	if !bytes.Equal(a.buf.Bytes(), content) {
		a.checkpoint()
		a.buf.Delete(0, a.buf.Len())
		a.buf.Insert(0, content)
	}
	a.saved = a.buf.Version()
	a.sel = text.Range{Anchor: a.clampToRune(a.sel.Anchor), Head: a.clampToRune(a.sel.Head)}
}

// clampToRune pulls off back inside the buffer and onto the start of a
// rune: after a reload the old offset may be past the end or mid-rune.
func (a *App) clampToRune(off int) int {
	off = min(off, a.buf.Len())
	for off > 0 && off < a.buf.Len() && !utf8.RuneStart(a.buf.Slice(off, off+1)[0]) {
		off--
	}
	return off
}
