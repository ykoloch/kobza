package main

import (
	"strings"

	"github.com/ykoloch/kobza/internal/lang"
	"github.com/ykoloch/kobza/internal/layout"
	"github.com/ykoloch/kobza/internal/render"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/view"
)

// pendingWindow is the prefix C-w and space w wait in: the next key is
// a window command.
const pendingWindow rune = 7

// the least a window may shrink to: room for a gutter and a few columns of
// text, two rows of text and the statusline.
const (
	minWindowWidth  = 12
	minWindowHeight = 3
)

// window is a way of looking at a buffer: where the cursor is in it and
// how far it is scrolled. Several windows can show one buffer, each with
// its own cursor.
//
// The window with the cursor keeps its state in the App's live fields,
// like the current buffer does (see doc), and its own sel and top are
// stale; the others are read from here. The active window always shows
// the current buffer, so its doc is not kept up to date either.
type window struct {
	doc *doc
	sel text.Selection
	top int
	sub int // the row of the top line, when it is wrapped
}

// windowSet is the text area's windows. The zero value is one window with
// no bookkeeping at all: the tree is made on the first split.
type windowSet struct {
	tree    *layout.Tree
	byID    map[int]*window
	active  int
	watched map[*text.Buffer]bool
}

// windowCount is how many windows the text area is cut into.
func (a *App) windowCount() int {
	if a.wins.tree == nil {
		return 1
	}
	return a.wins.tree.Len()
}

// windowArea is the screen area the windows share.
func (a *App) windowArea() layout.Rect {
	if a.scr == nil {
		return layout.Rect{W: 80, H: 23}
	}
	return render.Area(a.scr, len(a.docs) > 1, a.treeShown, a.cfg.Editor.FileTree.Width)
}

// windowRects is each window's place on the screen.
func (a *App) windowRects() map[int]layout.Rect {
	if a.wins.tree == nil {
		return map[int]layout.Rect{1: a.windowArea()}
	}
	return a.wins.tree.Rects(a.windowArea())
}

// docPos is where d sits in the buffer list, or -1.
func (a *App) docPos(d *doc) int {
	for i, o := range a.docs {
		if o == d {
			return i
		}
	}
	return -1
}

func (a *App) ensureWindows() {
	if a.wins.tree != nil {
		return
	}
	a.stash()
	a.wins.tree = layout.New()
	a.wins.active = 1
	a.wins.byID = map[int]*window{1: {doc: a.docs[a.cur], sel: a.sel, top: a.top, sub: a.topSub}}
}

// saveWindow writes the live state into the active window, which is
// about to stop being the one the cursor is in.
func (a *App) saveWindow() {
	a.stash()
	w := a.wins.byID[a.wins.active]
	w.doc, w.sel, w.top, w.sub = a.docs[a.cur], a.sel, a.top, a.topSub
	a.watchWindows(w.doc.buf)
}

// enterWindow makes window id the one with the cursor: its buffer becomes
// the current one and its selection and scroll the live ones.
func (a *App) enterWindow(id int) {
	w := a.wins.byID[id]
	a.wins.active = id
	if i := a.docPos(w.doc); i >= 0 && i != a.cur {
		a.prev = a.cur
		a.cur = i
		a.load(a.docs[i])
	}
	a.count, a.pending = 0, 0
	a.sel = clampSelection(a.buf, w.sel)
	a.top = min(max(w.top, 0), max(a.buf.LineCount()-1, 0))
	a.topSub = w.sub
}

// focusWindow moves the cursor to window id.
func (a *App) focusWindow(id int) {
	if a.wins.tree == nil || id == a.wins.active || a.wins.byID[id] == nil {
		return
	}
	a.saveWindow()
	a.enterWindow(id)
}

// splitWindow cuts the active window in two along axis. The new window
// shows the same place in the same buffer and gets the cursor.
func (a *App) splitWindow(axis layout.Axis) {
	a.ensureWindows()
	a.saveWindow()
	here := a.wins.byID[a.wins.active]
	id := a.wins.tree.Split(a.wins.active, axis)
	for _, r := range a.windowRects() {
		if r.W < minWindowWidth || r.H < minWindowHeight {
			a.wins.tree.Close(id)
			a.msg = message{text: "no room for another window", err: true}
			return
		}
	}
	a.wins.byID[id] = &window{doc: here.doc, sel: here.sel, top: here.top, sub: here.sub}
	// same buffer, same cursor, same scroll: the live state is the new
	// window's as it stands
	a.wins.active = id
}

// closeWindow takes the active window away; the buffer stays open. False
// when it is the only one.
func (a *App) closeWindow() bool {
	if a.windowCount() < 2 {
		return false
	}
	a.stash()
	gone := a.wins.active
	focus, ok := a.wins.tree.Close(gone)
	if !ok {
		return false
	}
	delete(a.wins.byID, gone)
	a.enterWindow(focus)
	return true
}

// onlyWindow closes every window but the active one.
func (a *App) onlyWindow() {
	if a.windowCount() < 2 {
		return
	}
	a.stash()
	a.wins.tree.Only(a.wins.active)
	a.wins.byID = map[int]*window{a.wins.active: a.wins.byID[a.wins.active]}
}

// moveWindow gives the cursor to the neighbour in direction d. The file
// tree, when shown, is the pane left of all the windows: Left from the
// leftmost one goes into it, and Right from it comes back, the tree staying
// where it is.
func (a *App) moveWindow(d layout.Dir) {
	if a.treeFocus {
		if d == layout.Right {
			a.treeFocus = false
		}
		return
	}
	if a.windowCount() >= 2 {
		if id, ok := a.wins.tree.Neighbor(a.windowArea(), a.wins.active, d); ok {
			a.focusWindow(id)
			return
		}
	}
	if d == layout.Left && a.treeShown && a.tree != nil {
		a.treeFocus = true
	}
}

// cycleWindow gives the cursor to the next window in layout order, or
// the previous one for a negative by, wrapping round.
func (a *App) cycleWindow(by int) {
	if a.windowCount() < 2 {
		return
	}
	a.focusWindow(a.wins.tree.Cycle(a.wins.active, by))
}

// shownElsewhere reports whether a window other than the active one
// shows the current buffer.
func (a *App) shownElsewhere() bool {
	for id, w := range a.wins.byID {
		if id != a.wins.active && w.doc == a.docs[a.cur] {
			return true
		}
	}
	return false
}

// quitWindow is :q: with several windows it closes the active one, refusing
// when that would lose changes nobody else is showing; with one it asks to
// quit the editor, which refuses over unsaved changes in any buffer.
func (a *App) quitWindow(force bool) (quit bool) {
	if a.windowCount() < 2 {
		if !force && a.anyModified() {
			a.msg = message{text: "unsaved changes: :w to save, :q! to discard", err: true}
			return false
		}
		return true
	}
	a.stash()
	if !force && a.modified() && !a.shownElsewhere() {
		a.msg = message{text: "unsaved changes: :w to save, :q! to discard", err: true}
		return false
	}
	a.closeWindow()
	return false
}

// forgetDoc points the windows that showed a closed buffer at its
// replacement.
func (a *App) forgetDoc(gone, instead *doc) {
	for _, w := range a.wins.byID {
		if w.doc == gone {
			w.doc = instead
		}
	}
}

// watchWindows makes the selections of the windows that are not active
// follow the edits made to buf from the one that is.
func (a *App) watchWindows(buf *text.Buffer) {
	if a.wins.watched[buf] {
		return
	}
	if a.wins.watched == nil {
		a.wins.watched = map[*text.Buffer]bool{}
	}
	a.wins.watched[buf] = true
	buf.Watch(func(start, removed, added int) {
		for id, w := range a.wins.byID {
			if id == a.wins.active || w.doc == nil || w.doc.buf != buf {
				continue
			}
			w.sel = w.sel.Transform(func(r text.Range) text.Range {
				return text.Range{
					Anchor: shiftOffset(r.Anchor, start, removed, added),
					Head:   shiftOffset(r.Head, start, removed, added),
				}
			})
		}
	})
}

// shiftOffset is where byte p lands after removed bytes at start went and
// added came; a place inside the removed text lands at its start.
func shiftOffset(p, start, removed, added int) int {
	switch {
	case p <= start:
		return p
	case p < start+removed:
		return start
	}
	return p - removed + added
}

// clampSelection pulls every range of sel back inside buf and onto the
// start of a rune: undo and reload don't tell the windows of their edits.
func clampSelection(buf *text.Buffer, sel text.Selection) text.Selection {
	return sel.Transform(func(r text.Range) text.Range {
		return text.Range{Anchor: clampOffset(buf, r.Anchor), Head: clampOffset(buf, r.Head)}
	})
}

// windowsView is what the renderer needs to draw the windows: the layout,
// and the text, cursor and scroll of each window that is not the active one.
func (a *App) windowsView() *render.Windows {
	rects := a.windowRects()
	live := a.docs[a.cur]
	others := map[int]render.Pane{}
	for id, w := range a.wins.byID {
		if id == a.wins.active {
			continue
		}
		d := w.doc
		st := render.Status{
			Path: d.path, Modified: d.modified(), Folds: &d.folds,
			Hints: a.hintsFor(d.buf), Signs: a.signsFor(d.path), Diags: a.diagSpansFor(d.buf, d.path),
			Wrap: a.wrapOptions(),
		}
		if d == live {
			st.Path, st.Modified, st.Folds, st.Spans = a.path, a.modified(), &a.folds, a.syn.spans
			st.Git = a.git.marks
		} else {
			d.syn.refresh(d.buf, d.path)
			st.Spans = d.syn.spans
			d.git.refresh(d.buf, d.path)
			st.Git = d.git.marks
		}
		st.Lang = lang.Detect(st.Path)
		w.sel = clampSelection(d.buf, w.sel)
		lay := a.layoutOf(d.buf, st.Folds, rects[id].W)
		cursorRow, _ := lay.RowOf(w.sel.Primary().Cursor(d.buf))
		top := lay.Scroll(view.Pos{Line: w.top, Sub: w.sub}, max(rects[id].H-1, 0), cursorRow)
		w.top, w.sub = top.Line, top.Sub
		st.TopSub = w.sub
		others[id] = render.Pane{Buf: d.buf, Top: w.top, Sel: w.sel, Status: st}
	}
	return &render.Windows{Tree: a.wins.tree, Active: a.wins.active, Others: others}
}

// windowMenu is what the hint box shows while a window command waits for
// its key.
func (a *App) windowMenu() *render.Info {
	info := &render.Info{Title: "Window"}
	for _, c := range commands {
		if key, ok := strings.CutPrefix(c.keys, "C-w "); ok {
			info.Rows = append(info.Rows, [2]string{key, c.doc})
		}
	}
	return info
}

func windowCommands() []command {
	return []command{
		{name: "window_prefix", keys: "C-w", prefix: true, run: func(a *App, _ int) { a.pending = pendingWindow }},
		{name: "window_menu", doc: "Window commands", keys: "space w", run: func(a *App, _ int) { a.pending = pendingWindow }},
		{name: "vsplit", doc: "Split the window, the new one to the right", keys: "C-w v", run: func(a *App, _ int) { a.splitWindow(layout.SideBySide) }},
		{name: "hsplit", doc: "Split the window, the new one below", keys: "C-w s", run: func(a *App, _ int) { a.splitWindow(layout.Stacked) }},
		{name: "jump_view_left", doc: "Go to the window on the left", keys: "C-w h", run: func(a *App, _ int) { a.moveWindow(layout.Left) }},
		{name: "jump_view_down", doc: "Go to the window below", keys: "C-w j", run: func(a *App, _ int) { a.moveWindow(layout.Down) }},
		{name: "jump_view_up", doc: "Go to the window above", keys: "C-w k", run: func(a *App, _ int) { a.moveWindow(layout.Up) }},
		{name: "jump_view_right", doc: "Go to the window on the right", keys: "C-w l", run: func(a *App, _ int) { a.moveWindow(layout.Right) }},
		{name: "rotate_view", doc: "Go to the next window", keys: "C-w w", run: func(a *App, _ int) { a.cycleWindow(1) }},
		{name: "rotate_view_reverse", doc: "Go to the previous window", keys: "C-w W", run: func(a *App, _ int) { a.cycleWindow(-1) }},
		{name: "wclose", doc: "Close the window; the buffer stays open", keys: "C-w q", run: func(a *App, _ int) {
			if !a.closeWindow() {
				a.msg = message{text: "this is the only window", err: true}
			}
		}},
		{name: "wonly", doc: "Close every window but this one", keys: "C-w o", run: func(a *App, _ int) { a.onlyWindow() }},
	}
}
