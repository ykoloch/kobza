package main

import (
	"github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/lsp"
	"github.com/ykoloch/kobza/internal/text"
)

// snippetState is a completed snippet whose tabstops are still ahead:
// Tab goes to the next, Shift-Tab to the one before. A stop with a
// default is selected, and typing over it replaces it.
type snippetState struct {
	buf   *text.Buffer
	stops [][2]int // absolute byte ranges, in the order they are visited
	idx   int
	fresh bool // the current stop's default is selected and untouched
}

// startSnippet makes the tabstops of an inserted snippet live and goes to
// the first. base is where its text starts in the buffer.
func (a *App) startSnippet(stops []lsp.Stop, base int) {
	a.snip = nil
	if len(stops) == 0 {
		return
	}
	s := &snippetState{buf: a.buf, idx: -1}
	for _, st := range stops {
		s.stops = append(s.stops, [2]int{base + st.Start, base + st.End})
	}
	a.snip = s
	a.watchSnippets(a.buf)
	a.snippetGo(1)
}

// watchSnippets makes the tabstops of a snippet in buf follow its edits.
func (a *App) watchSnippets(buf *text.Buffer) {
	if a.snipWatched[buf] {
		return
	}
	if a.snipWatched == nil {
		a.snipWatched = map[*text.Buffer]bool{}
	}
	a.snipWatched[buf] = true
	buf.Watch(func(start, removed, added int) {
		if s := a.snip; s != nil && s.buf == buf {
			s.shift(start, removed, added)
		}
	})
}

// shift moves the stops through an edit. Text typed at the current stop
// grows it; stops after it move on.
func (s *snippetState) shift(start, removed, added int) {
	at := func(p int, grow bool) int {
		switch {
		case p < start || p == start && !grow:
			return p
		case p < start+removed:
			return start
		}
		return p - removed + added
	}
	for i := range s.stops {
		cur := i == s.idx
		s.stops[i] = [2]int{at(s.stops[i][0], false), at(s.stops[i][1], cur)}
	}
}

// snippetGo moves to the stop n steps on and puts the cursor there: the
// default selected, or a bare cursor. Past the last stop the snippet ends.
func (a *App) snippetGo(n int) {
	s := a.snip
	if s == nil {
		return
	}
	i := s.idx + n
	if i < 0 {
		i = 0
	}
	if i >= len(s.stops) {
		// the last stop is where the cursor was meant to end
		if last := s.stops[len(s.stops)-1]; s.idx >= 0 {
			a.sel = text.Single(text.Range{Anchor: last[1], Head: last[1]})
		}
		a.snip = nil
		return
	}
	s.idx = i
	st := s.stops[i]
	s.fresh = st[1] > st[0]
	a.sel = text.Single(text.Range{Anchor: st[0], Head: st[1]})
	if !s.fresh {
		a.sel = text.Single(text.Range{Anchor: st[1], Head: st[1]})
	}
	// the stop that is the end (number 0, or the only one) finishes it
	if i == len(s.stops)-1 && !s.fresh {
		a.snip = nil
	}
}

// snippetKey handles Tab and Shift-Tab while a snippet is open, and the
// first rune or Backspace over a selected default, which replaces it.
// True when the key is dealt with.
func (a *App) snippetKey(ev *tcell.EventKey) bool {
	s := a.snip
	if s == nil || s.buf != a.buf {
		return false
	}
	switch ev.Key() {
	case tcell.KeyTab:
		a.snippetGo(1)
		return true
	case tcell.KeyBacktab:
		a.snippetGo(-1)
		return true
	case tcell.KeyRune, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyDelete:
		if !s.fresh {
			return false
		}
		s.fresh = false
		r := a.sel.Primary()
		lo, hi := min(r.Anchor, r.Head), max(r.Anchor, r.Head)
		a.buf.Delete(lo, hi)
		a.sel = text.Single(text.Range{Anchor: lo, Head: lo})
		// the key that cut it is spent; a rune goes on to be typed
		return ev.Key() != tcell.KeyRune
	}
	return false
}
