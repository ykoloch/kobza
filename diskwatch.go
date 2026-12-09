package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/vcs"
)

// diskPoll is how often the open files are looked at; the editor also looks
// when the terminal gets the focus back, which is when most changes made
// elsewhere are noticed.
const diskPoll = time.Second

// fileStamp is what the disk says about a file: enough to tell that
// someone wrote it since.
type fileStamp struct {
	mod, size int64
	exists    bool
}

func diskStamp(path string) fileStamp {
	info, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{mod: info.ModTime().UnixNano(), size: info.Size(), exists: true}
}

// noteDisk records how the file at path looked when its content was last
// read or written here: what the buffer is a copy of.
func (a *App) noteDisk(path string, st fileStamp) {
	if a.disk == nil {
		a.disk = map[string]fileStamp{}
	}
	a.disk[absPath(path)] = st
	delete(a.diskWarned, absPath(path))
}

// watchDisk looks at the files every diskPoll for as long as the editor
// runs; the looking itself is done in the main loop, where the buffers are.
func (a *App) watchDisk() {
	go func() {
		for range time.Tick(diskPoll) {
			a.post(a.checkDisk)
		}
	}()
}

// checkDisk notices files changed by someone else. A buffer with no edits
// of its own takes the new content, as a GUI editor does; one with edits
// is left alone, its owner told, and written only by :w!.
func (a *App) checkDisk() {
	if !a.cfg.Editor.AutoReload {
		return
	}
	a.stash()
	var reload []int
	var told []string
	for i, d := range a.docs {
		if d.path == "" || d.practice {
			continue
		}
		key := absPath(d.path)
		was, known := a.disk[key]
		now := diskStamp(d.path)
		if !known {
			a.noteDisk(d.path, now)
			continue
		}
		if now == was {
			continue
		}
		switch {
		case !d.modified() && now.exists:
			// a word half typed isn't moved from under the cursor
			if i == a.cur && a.mode == mode.Insert {
				continue
			}
			reload = append(reload, i)
		case !d.modified():
			// gone: the buffer stays, and the next write makes the file again
			a.noteDisk(d.path, now)
			told = append(told, tabName(d.path)+" was deleted on disk")
		case a.diskWarned[key] != now:
			if a.diskWarned == nil {
				a.diskWarned = map[string]fileStamp{}
			}
			a.diskWarned[key] = now
			told = append(told, tabName(d.path)+" changed on disk: :reload takes it, :w! overwrites it")
		}
	}

	var names []string
	for _, i := range reload {
		a.withDoc(i, func() {
			if a.reloadFile() {
				names = append(names, tabName(a.path))
			}
		})
	}
	switch {
	case len(told) > 0:
		a.msg = message{text: strings.Join(told, "; "), err: true}
	case len(names) > 0:
		a.msg = message{text: "reloaded, changed on disk: " + strings.Join(names, ", ")}
	}
}

// withDoc runs f with buffer i the live one, and puts the user back where
// they were: the buffer, the previous one and the keys half typed.
func (a *App) withDoc(i int, f func()) {
	a.stash()
	cur, prev, count, pending := a.cur, a.prev, a.count, a.pending
	a.switchTo(i)
	f()
	a.switchTo(cur)
	a.prev, a.count, a.pending = prev, count, pending
}

// staleOnDisk reports whether the file exists and has been written by
// someone else since this buffer read or wrote it: writing it now would
// throw their work away. A file the buffer has no record of is never stale.
func (a *App) staleOnDisk() bool {
	if a.path == "" {
		return false
	}
	was, known := a.disk[absPath(a.path)]
	now := diskStamp(a.path)
	return known && now.exists && now != was
}

// lineCol is a place in a text by its line and the bytes into it.
type lineCol struct{ line, col int }

// whereIn is the line and the column of each offset in buf.
func whereIn(buf *text.Buffer, offs []int) []lineCol {
	out := make([]lineCol, len(offs))
	for i, off := range offs {
		out[i].line, out[i].col = buf.LineOf(off)
	}
	return out
}

// carryLine is the line of the new text that line of the old one became,
// given the hunks between the two. A line in a changed stretch goes to the
// line as far from the stretch's top, or to its last line if the new one is
// shorter.
func carryLine(hunks []vcs.Hunk, line int) int {
	delta := 0
	for _, h := range hunks {
		if line < h.OldStart {
			break
		}
		if line < h.OldEnd {
			return min(h.Start+line-h.OldStart, max(h.End-1, h.Start))
		}
		delta += (h.End - h.Start) - (h.OldEnd - h.OldStart)
	}
	return line + delta
}

// reloadFile is reload, saying whether it changed the buffer.
func (a *App) reloadFile() bool {
	if a.path == "" {
		return false
	}
	// looked at before it is read: a write between the two is seen next time
	stamp := diskStamp(a.path)
	content, err := os.ReadFile(a.path)
	if err != nil {
		a.noteDisk(a.path, stamp)
		a.msg = message{text: fmt.Sprintf("can't reload %s: %v", a.path, err), err: true}
		return false
	}
	old := a.buf.Bytes()
	changed := string(old) != string(content)
	if !changed {
		a.noteDisk(a.path, stamp)
		a.saved = a.buf.Version()
		return false
	}

	// a reload leaves the cursor on the same line of text, not on the same
	// byte: the lines the file gained or lost above it move it
	// where the selection is, in lines of the old text
	ranges := a.sel.Ranges()
	var offs []int
	for _, r := range ranges {
		offs = append(offs, r.Anchor, r.Head)
	}
	at := whereIn(a.buf, offs)
	hunks := vcs.Diff(old, content)

	a.checkpoint()
	a.buf.Delete(0, a.buf.Len())
	a.buf.Insert(0, content)
	a.noteDisk(a.path, stamp)
	a.saved = a.buf.Version()

	carry := func(p lineCol) int {
		line := min(carryLine(hunks, p.line), a.buf.LineCount()-1)
		col := min(p.col, len(a.buf.Line(line)))
		return a.clampToRune(a.buf.Offset(line, col))
	}
	moved := make([]text.Range, len(ranges))
	for i := range ranges {
		moved[i] = text.Range{Anchor: carry(at[2*i]), Head: carry(at[2*i+1])}
	}
	a.sel = text.NewSelection(moved, a.sel.PrimaryIndex())
	return true
}
