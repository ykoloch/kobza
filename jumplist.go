package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/text"
)

// jumpCapacity is how many places the jumplist keeps.
const jumpCapacity = 30

// spot is a buffer and the selection in it.
type spot struct {
	buf *text.Buffer
	sel text.Selection
}

func (j spot) same(o spot) bool { return j.buf == o.buf && jumpSame(j.sel, o.sel) }

// jumpSame reports whether two selections have the same ranges.
func jumpSame(x, y text.Selection) bool {
	if x.Len() != y.Len() {
		return false
	}
	a, b := x.Ranges(), y.Ranges()
	for i := range a {
		if a[i].Anchor != b[i].Anchor || a[i].Head != b[i].Head {
			return false
		}
	}
	return x.PrimaryIndex() == y.PrimaryIndex()
}

// jumpList is the places the cursor was before it leapt, with a position
// in them for C-o and C-i, as in Helix: cur == len(jumps) is "at the end".
type jumpList struct {
	jumps []spot
	cur   int
}

// push records a place. A jump made after going back drops what lay
// ahead, as a browser's history does; the same place twice in a row is
// kept once.
func (l *jumpList) push(j spot) (removedFront int) {
	l.jumps = l.jumps[:min(l.cur, len(l.jumps))]
	if n := len(l.jumps); n > 0 && l.jumps[n-1].same(j) {
		l.cur = len(l.jumps)
		return 0
	}
	for len(l.jumps) >= jumpCapacity {
		l.jumps = l.jumps[1:]
		removedFront++
	}
	l.jumps = append(l.jumps, j)
	l.cur = len(l.jumps)
	return removedFront
}

// forward is the place n steps ahead; false when there is none.
func (l *jumpList) forward(n int) (spot, bool) {
	if l.cur+n < len(l.jumps) {
		l.cur += n
		return l.jumps[l.cur], true
	}
	return spot{}, false
}

// backward is the place n steps back from here, which is remembered first
// if this is the end of the list, so C-i can return to it.
func (l *jumpList) backward(n int, here spot) (spot, bool) {
	if l.cur < n {
		return spot{}, false
	}
	cur := l.cur - n
	if l.cur == len(l.jumps) {
		removed := l.push(here)
		cur = max(cur-removed, 0)
	}
	l.cur = cur
	// don't "jump" to where we already are
	if l.jumps[l.cur].same(here) {
		if l.cur == 0 {
			return spot{}, false
		}
		l.cur--
	}
	return l.jumps[l.cur], true
}

// drop forgets the places in a buffer that is gone, keeping the position.
func (l *jumpList) drop(buf *text.Buffer) {
	kept := l.jumps[:0]
	cur := l.cur
	for i, j := range l.jumps {
		if j.buf == buf {
			if i < l.cur {
				cur--
			}
			continue
		}
		kept = append(kept, j)
	}
	l.jumps, l.cur = kept, max(cur, 0)
}

// pushJump remembers where the cursor is, before a command that leaps.
func (a *App) pushJump() {
	a.watchJumps(a.buf)
	a.jumps.push(spot{a.buf, a.sel})
}

// watchJumps makes the places saved in buf follow its edits.
func (a *App) watchJumps(buf *text.Buffer) {
	if a.jumpWatched[buf] {
		return
	}
	if a.jumpWatched == nil {
		a.jumpWatched = map[*text.Buffer]bool{}
	}
	a.jumpWatched[buf] = true
	buf.Watch(func(start, removed, added int) { a.jumps.shift(buf, start, removed, added) })
}

// shift moves the places in buf through an edit: removed bytes at start
// went, added came. A place inside the removed text lands at its start.
func (l *jumpList) shift(buf *text.Buffer, start, removed, added int) {
	at := func(p int) int {
		switch {
		case p <= start:
			return p
		case p < start+removed:
			return start
		}
		return p - removed + added
	}
	for i, j := range l.jumps {
		if j.buf == buf {
			l.jumps[i].sel = j.sel.Transform(func(r text.Range) text.Range {
				return text.Range{Anchor: at(r.Anchor), Head: at(r.Head)}
			})
		}
	}
}

// saveSelection is C-s: put the selection in the jumplist by hand.
func (a *App) saveSelection() {
	a.pushJump()
	a.msg = message{text: "selection saved to the jumplist"}
}

// jumpBack is C-o, jumpForward C-i: n places back or ahead.
func (a *App) jumpBack(n int) {
	j, ok := a.jumps.backward(n, spot{a.buf, a.sel})
	a.goToJump(j, ok)
}

func (a *App) jumpForward(n int) {
	j, ok := a.jumps.forward(n)
	a.goToJump(j, ok)
}

// goToJump moves to a spot, to another buffer if it is in one.
func (a *App) goToJump(j spot, ok bool) {
	if !ok {
		return
	}
	if j.buf != a.buf {
		a.stash()
		i := -1
		for k, d := range a.docs {
			if d.buf == j.buf {
				i = k
			}
		}
		if i < 0 {
			a.jumps.drop(j.buf)
			a.msg = message{text: "that buffer is closed", err: true}
			return
		}
		a.switchTo(i)
	}
	a.sel = j.sel.Transform(func(r text.Range) text.Range {
		return text.Range{Anchor: a.clampToRune(r.Anchor), Head: a.clampToRune(r.Head)}
	})
}

// jumpPicker is space j: the places, newest first, to jump to.
func (a *App) jumpPicker() {
	if len(a.jumps.jumps) == 0 {
		a.msg = message{text: "the jumplist is empty"}
		return
	}
	var rows [][]string
	var places []spot
	for i := len(a.jumps.jumps) - 1; i >= 0; i-- {
		j := a.jumps.jumps[i]
		cur := j.sel.Primary().Cursor(j.buf)
		line, col := j.buf.LineOf(cur)
		name := "[scratch]"
		for _, d := range a.docs {
			if d.buf == j.buf && d.path != "" {
				name = d.path
			}
		}
		if j.buf == a.buf && a.path != "" {
			name = a.path
		}
		src := strings.TrimSpace(string(j.buf.Line(line)))
		rows = append(rows, []string{fmt.Sprintf("%s:%d:%d", cwdRelative(name), line+1, col+1), src})
		places = append(places, j)
	}
	head, items := picker.Table([]string{"place", "text"}, rows)
	byItem := map[string]spot{}
	for i, it := range items {
		byItem[it] = places[i]
	}
	a.picker = picker.NewListPreview(items, func(item string) picker.Preview {
		j, ok := byItem[item]
		if !ok {
			return picker.Preview{}
		}
		line, _ := j.buf.LineOf(j.sel.Primary().Cursor(j.buf))
		name := strings.SplitN(item, ":", 2)[0]
		abs, _ := filepath.Abs(name)
		return picker.TextPreview(abs, append([]byte(nil), j.buf.Bytes()...), line)
	})
	a.picker.Header = head
	a.hooks.onPick = func(item string) bool {
		if j, ok := byItem[item]; ok {
			a.pushJump()
			a.goToJump(j, true)
		}
		return false
	}
}
