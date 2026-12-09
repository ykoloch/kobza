package view

import (
	"iter"
	"sync"
	"unicode/utf8"

	"github.com/ykoloch/kobza/internal/text"
)

// Pos is a row of the screen's text: row Sub of buffer line Line, the
// first row being 0. An unwrapped line has the one.
type Pos struct{ Line, Sub int }

// Before reports whether p is above q.
func (p Pos) Before(q Pos) bool {
	return p.Line < q.Line || p.Line == q.Line && p.Sub < q.Sub
}

// Layout is how a buffer's lines lie on the screen: which are folded away
// and how the long ones wrap. The screen, the scroll and the cursor's
// vertical moves all read the one layout.
type Layout struct {
	Buf   *text.Buffer
	Folds *Folds
	Wrap  Wrap
}

// segsOf is a line's content and the rows it takes. What it returns is
// shared: not to be changed.
func (l Layout) segsOf(line int) ([]byte, []Seg) {
	if !l.Wrap.Active() {
		content := l.Buf.Line(line)
		return content, []Seg{{End: len(content)}}
	}
	return segCache.get(l, line)
}

// segCache keeps the rows of the last few wrapped lines. A frame asks for
// the same line again and again (the scroll steps over its rows, the cursor
// looks for its own, the screen draws them), and breaking a line of a
// megabyte takes a frame's time.
var segCache segMemo

type segMemo struct {
	mu      sync.Mutex
	entries [8]segEntry
	next    int
}

// segEntry is what was worked out for one line of one content of a buffer
// under one wrap.
type segEntry struct {
	buf     *text.Buffer
	version int // of the buffer: its content, whatever the edits and undos
	line    int
	wrap    Wrap
	content []byte
	segs    []Seg
}

func (m *segMemo) get(l Layout, line int) ([]byte, []Seg) {
	version := l.Buf.Version()
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.entries {
		if e.buf == l.Buf && e.version == version && e.line == line && e.wrap == l.Wrap {
			return e.content, e.segs
		}
	}
	content := l.Buf.Line(line)
	e := segEntry{l.Buf, version, line, l.Wrap, content, l.Wrap.Segments(content)}
	m.entries[m.next] = e
	m.next = (m.next + 1) % len(m.entries)
	return e.content, e.segs
}

// rowsIn is how many rows a line takes.
func (l Layout) rowsIn(line int) int {
	if !l.Wrap.Active() {
		return 1
	}
	_, segs := l.segsOf(line)
	return len(segs)
}

// Clamp is p made a row that exists: in the buffer, not inside a fold, a
// row of its line. The scroll of a window outlives edits and resizes.
func (l Layout) Clamp(p Pos) Pos {
	p.Line = min(max(p.Line, 0), max(l.Buf.LineCount()-1, 0))
	if f, ok := l.Folds.At(p.Line); ok {
		p.Line = f.Start
	}
	p.Sub = min(max(p.Sub, 0), l.rowsIn(p.Line)-1)
	return p
}

// Rows yields the rows of the buffer from top down, the folded lines left
// out.
func (l Layout) Rows(top Pos) iter.Seq[Row] {
	return func(yield func(Row) bool) {
		top = l.Clamp(top)
		sub := top.Sub
		for line := top.Line; line < l.Buf.LineCount(); {
			content, segs := l.segsOf(line)
			start := l.Buf.Offset(line, 0)
			next := l.Folds.Next(line)
			for i := sub; i < len(segs); i++ {
				s := segs[i]
				row := Row{
					Line: line, Start: start + s.Start, Content: content[s.Start:s.End],
					Seg: i, Last: i == len(segs)-1, Indent: s.Indent, X: s.X,
				}
				if row.Last && next > line+1 {
					row.Folded = next - line - 1
				}
				if !yield(row) {
					return
				}
			}
			sub = 0
			line = next
		}
	}
}

// RowOf is the row offset off is on, and the column it is drawn at: the
// cell after a line's last rune is on its last row.
func (l Layout) RowOf(off int) (Pos, int) {
	line, lineOff := l.Buf.LineOf(off)
	content, segs := l.segsOf(line)
	i := 0
	for i < len(segs)-1 && lineOff >= segs[i].End {
		i++
	}
	x := segs[i].X
	for _, r := range string(content[segs[i].Start:lineOff]) {
		x = RuneEnd(r, x)
	}
	return Pos{line, i}, x
}

// OffsetAt is the offset of the rune drawn at column col of a row: the
// first if col is left of the text, and for a column past the end the row's
// last rune, or on a line's last row the cell after it, as Column does.
func (l Layout) OffsetAt(p Pos, col int) int {
	content, segs := l.segsOf(p.Line)
	p.Sub = min(max(p.Sub, 0), len(segs)-1)
	s := segs[p.Sub]
	base := l.Buf.Offset(p.Line, 0)
	x := s.X
	for i, r := range string(content[s.Start:s.End]) {
		end := RuneEnd(r, x)
		if col < end {
			return base + s.Start + i
		}
		x = end
	}
	if p.Sub == len(segs)-1 || s.End == s.Start {
		return base + s.End
	}
	_, size := utf8.DecodeLastRune(content[:s.End])
	return base + s.End - size
}

// Step is the row below p (dir > 0) or above it; false at the buffer's
// edge.
func (l Layout) Step(p Pos, dir int) (Pos, bool) {
	if dir > 0 {
		if p.Sub+1 < l.rowsIn(p.Line) {
			return Pos{p.Line, p.Sub + 1}, true
		}
		next := l.Folds.Next(p.Line)
		if next >= l.Buf.LineCount() {
			return p, false
		}
		return Pos{next, 0}, true
	}
	if p.Sub > 0 {
		return Pos{p.Line, p.Sub - 1}, true
	}
	if p.Line == 0 {
		return p, false
	}
	prev := l.Folds.Prev(p.Line)
	return Pos{prev, l.rowsIn(prev) - 1}, true
}

// Move is p moved n rows down, or up for a negative n, as far as the
// buffer goes.
func (l Layout) Move(p Pos, n int) Pos {
	dir := 1
	if n < 0 {
		dir, n = -1, -n
	}
	for ; n > 0; n-- {
		next, ok := l.Step(p, dir)
		if !ok {
			break
		}
		p = next
	}
	return p
}

// Last is the buffer's last row.
func (l Layout) Last() Pos {
	return l.Clamp(Pos{Line: l.Buf.LineCount() - 1, Sub: 1 << 30})
}

// Scroll returns the new top, the first row shown, so the cursor's row has
// ScrollOff rows of context above and below it on a screen of height rows.
// Like Scroll, but for rows: folded lines count as none, wrapped ones as
// many as they take.
func (l Layout) Scroll(top Pos, height int, cursor Pos) Pos {
	top = l.Clamp(top)
	if height <= 0 {
		return top
	}
	// capped so the margins leave at least one row for the cursor
	so := min(ScrollOff, (height-1)/2)

	// above the screen: the cursor's row becomes the first allowed one
	if cursor.Before(top) {
		return l.Move(cursor, -so)
	}
	d := 0 // the cursor's row on the screen, counted no further than it matters
	for p := top; p != cursor && d < height; d++ {
		next, ok := l.Step(p, 1)
		if !ok {
			break
		}
		p = next
	}
	switch {
	case d >= height-so: // below it: the cursor's row becomes the last allowed one
		return l.Move(cursor, -(height - 1 - so))
	case d < so:
		return l.Move(cursor, -so)
	}
	return top
}
