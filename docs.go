package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ykoloch/kobza/internal/history"
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/render"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/view"
)

// doc is an open buffer's own state. The App's fields of the same names
// are the current buffer's live copy: switching writes them into the
// doc being left (stash) and reads them from the one entered (load).
type doc struct {
	buf         *text.Buffer
	sel         text.Selection
	hist        history.History
	path        string
	saved       int
	top         int
	topSub      int // the row of the top line, when it is wrapped
	folds       view.Folds
	insertSaved bool
	// a practice buffer, like the tutorial: edits are never saved and never
	// count as unsaved changes
	practice bool

	syn syntaxCache
	git gitCache
}

// modified reports unsaved changes in the buffer.
func (d *doc) modified() bool { return !d.practice && d.buf.Version() != d.saved }

// ensureDocs makes the list hold the current buffer at least.
func (a *App) ensureDocs() {
	if len(a.docs) == 0 {
		a.docs = []*doc{{}}
		a.cur = 0
	}
}

// stash saves the live state into the current doc.
func (a *App) stash() {
	a.ensureDocs()
	*a.docs[a.cur] = doc{
		buf: a.buf, sel: a.sel, hist: a.hist, path: a.path, saved: a.saved, top: a.top, topSub: a.topSub, folds: a.folds,
		insertSaved: a.insertSaved,
		practice:    a.practice,
		syn:         a.syn,
		git:         a.git,
	}
}

// load makes d the live state.
func (a *App) load(d *doc) {
	a.buf, a.sel, a.hist, a.path, a.saved, a.top, a.topSub = d.buf, d.sel, d.hist, d.path, d.saved, d.top, d.topSub
	a.folds = d.folds
	a.insertSaved = d.insertSaved
	a.practice = d.practice
	a.syn = d.syn
	a.git = d.git
	a.count, a.pending = 0, 0
}

// switchTo makes buffer i the current one.
func (a *App) switchTo(i int) {
	a.stash()
	if i < 0 || i >= len(a.docs) || i == a.cur {
		return
	}
	a.prev = a.cur
	a.cur = i
	a.load(a.docs[i])
}

// addDoc appends a buffer and switches to it. The initial empty scratch
// buffer, when nothing was done to it, is replaced instead.
func (a *App) addDoc(d *doc) {
	a.stash()
	if cur := a.docs[a.cur]; len(a.docs) == 1 && cur.path == "" && cur.buf.Len() == 0 && cur.buf.Version() == cur.saved {
		*cur = *d
		a.load(cur)
		return
	}
	a.docs = append(a.docs, d)
	a.prev = a.cur
	a.cur = len(a.docs) - 1
	a.load(d)
}

// docIndex is the buffer holding the file at path, or -1. The same file
// under another spelling counts: on macOS, where "Foo.go" and "foo.go" are
// one file, or through a link.
func (a *App) docIndex(path string) int {
	a.stash()
	want, wantErr := os.Stat(path)
	for i, d := range a.docs {
		if d.path == "" {
			continue
		}
		if absPath(d.path) == absPath(path) {
			return i
		}
		if have, err := os.Stat(d.path); wantErr == nil && err == nil && os.SameFile(want, have) {
			return i
		}
	}
	return -1
}

// anyModified reports whether any buffer has unsaved changes.
func (a *App) anyModified() bool {
	a.stash()
	for _, d := range a.docs {
		if d.modified() {
			return true
		}
	}
	return false
}

// closeDoc closes the current buffer, refusing over unsaved changes
// unless force. The last one is replaced by an empty scratch buffer.
func (a *App) closeDoc(force bool) {
	if a.modified() && !force {
		a.msg = message{text: "unsaved changes: :w to save, :bc! to discard", err: true}
		return
	}
	a.stash()
	rememberFolds(a.docs[a.cur])
	if a.syn.session != nil && len(a.docs) > 0 {
		a.syn.session.Close()
	}
	closing := a.cur
	gone := a.docs[closing]
	if len(a.docs) == 1 {
		a.docs[0] = &doc{buf: text.New(nil)}
		a.load(a.docs[0])
		a.forgetDoc(gone, a.docs[0])
		return
	}
	next := a.prev
	a.docs = append(a.docs[:closing], a.docs[closing+1:]...)
	if next > closing {
		next--
	}
	if next == closing || next < 0 || next >= len(a.docs) {
		next = min(closing, len(a.docs)-1)
	}
	a.cur, a.prev = next, next
	a.load(a.docs[next])
	a.forgetDoc(gone, a.docs[next])
}

// cycle moves to the next or previous buffer, wrapping round.
func (a *App) cycle(by int) {
	a.stash()
	n := len(a.docs)
	a.switchTo(((a.cur+by)%n + n) % n)
}

// forEachDoc runs f with each buffer current, then returns to the one
// the user was in.
func (a *App) forEachDoc(f func()) {
	a.stash()
	start := a.cur
	for i := range a.docs {
		a.switchTo(i)
		f()
	}
	a.switchTo(start)
}

// writeAll saves every buffer that has changes and a name.
func (a *App) writeAll() bool {
	n, ok := 0, true
	var failure message
	a.forEachDoc(func() {
		if !a.modified() {
			return
		}
		if !a.write(nil) {
			ok = false
			failure = a.msg
			return
		}
		n++
	})
	switch {
	case !ok:
		a.msg = failure
	default:
		a.msg = message{text: fmt.Sprintf("%d buffers written", n)}
	}
	return ok
}

// reloadAll rereads every named buffer from disk.
func (a *App) reloadAll() {
	n := 0
	a.forEachDoc(func() {
		if a.path != "" {
			a.reload()
			n++
		}
	})
	a.msg = message{text: fmt.Sprintf("%d buffers reloaded", n)}
}

// tabs are the buffers as the bufferline shows them.
func (a *App) tabs() []render.Tab {
	a.stash()
	out := make([]render.Tab, len(a.docs))
	for i, d := range a.docs {
		out[i] = render.Tab{Name: tabName(d.path), Modified: d.modified(), Active: i == a.cur}
	}
	return out
}

func tabName(path string) string {
	if path == "" {
		return "[scratch]"
	}
	return filepath.Base(path)
}

// bufferPicker lists the buffers; Enter switches to one.
func (a *App) bufferPicker() {
	a.stash()
	byItem := map[string]int{}
	var items []string
	for i, d := range a.docs {
		flags := " "
		if d.modified() {
			flags = "+"
		}
		if i == a.cur {
			flags += "*"
		}
		name := d.path
		if name == "" {
			name = "[scratch]"
		}
		item := fmt.Sprintf("%-3s %-2s %s", strconv.Itoa(i+1), flags, name)
		items = append(items, item)
		byItem[item] = i
	}
	a.picker = picker.NewList(items)
	a.hooks.onPick = func(item string) bool {
		a.switchTo(byItem[item])
		return false
	}
}

// bufferArg parses ":b 2" and ":b name": a number, or a part of a path.
func (a *App) bufferArg(arg string) {
	a.stash()
	if n, err := strconv.Atoi(arg); err == nil && n >= 1 && n <= len(a.docs) {
		a.switchTo(n - 1)
		return
	}
	for i, d := range a.docs {
		if strings.Contains(d.path, arg) {
			a.switchTo(i)
			return
		}
	}
	a.msg = message{text: "no such buffer: " + arg, err: true}
}
