package edit

import (
	"sort"
	"strings"

	"github.com/ykoloch/kobza/internal/text"
)

// selectedLines are the lines the selection touches, each once, in order.
// A range that ends exactly at the start of a line doesn't take that line.
func selectedLines(buf *text.Buffer, sel text.Selection) []int {
	seen := map[int]bool{}
	for _, r := range sel.Ranges() {
		first, _ := buf.LineOf(r.From())
		to := r.To()
		if to > r.From() {
			to--
		}
		last, _ := buf.LineOf(to)
		for l := first; l <= last; l++ {
			seen[l] = true
		}
	}
	lines := make([]int, 0, len(seen))
	for l := range seen {
		lines = append(lines, l)
	}
	sort.Ints(lines)
	return lines
}

// shift is a change at a position: delta bytes more (or fewer) from at on.
type shift struct {
	at, delta, removed int
	text               string // what is put in at `at`, for an insertion
}

// remap carries an offset through shifts: text inserted at or before it
// pushes it on, text removed before it pulls it back to the cut.
func remap(off int, shifts []shift, isEnd bool) int {
	out := off
	for _, s := range shifts {
		switch {
		// text put in right at the end of a range stays outside it
		case s.delta >= 0 && (off > s.at || off == s.at && !isEnd):
			out += s.delta
		case s.delta < 0 && off >= s.at+s.removed:
			out += s.delta
		case s.delta < 0 && off > s.at:
			out -= off - s.at
		}
	}
	return out
}

// Indent puts unit, n times, at the start of every line the selection
// touches (empty lines are left empty), and keeps the selection on the
// same text.
func Indent(buf *text.Buffer, sel text.Selection, unit string, n int) text.Selection {
	pad := strings.Repeat(unit, n)
	var shifts []shift
	for _, l := range selectedLines(buf, sel) {
		start := buf.Offset(l, 0)
		if len(buf.Line(l)) == 0 || string(buf.Line(l)) == "\n" {
			continue
		}
		shifts = append(shifts, shift{at: start, delta: len(pad), text: pad})
	}
	return apply(buf, sel, shifts)
}

// Unindent takes up to n units of indentation off every line the
// selection touches: a tab, or as many spaces as the unit has.
func Unindent(buf *text.Buffer, sel text.Selection, unit string, width, n int) text.Selection {
	var shifts []shift
	for _, l := range selectedLines(buf, sel) {
		start := buf.Offset(l, 0)
		line := buf.Line(l)
		cut := 0
		for range n {
			switch {
			case cut < len(line) && line[cut] == '\t':
				cut++
			default:
				k := 0
				for k < width && cut+k < len(line) && line[cut+k] == ' ' {
					k++
				}
				cut += k
			}
		}
		if cut > 0 {
			shifts = append(shifts, shift{at: start, delta: -cut, removed: cut})
		}
	}
	return apply(buf, sel, shifts)
}

// apply makes the shifts last first, so none moves another, and carries
// the selection through them.
func apply(buf *text.Buffer, sel text.Selection, shifts []shift) text.Selection {
	for i := len(shifts) - 1; i >= 0; i-- {
		s := shifts[i]
		if s.removed > 0 {
			buf.Delete(s.at, s.at+s.removed)
		}
		if s.text != "" {
			buf.Insert(s.at, []byte(s.text))
		}
	}
	return sel.Transform(func(r text.Range) text.Range {
		from, to := remap(r.From(), shifts, false), remap(r.To(), shifts, true)
		if r.Anchor <= r.Head {
			r.Anchor, r.Head = from, max(from, to)
		} else {
			r.Anchor, r.Head = max(from, to), from
		}
		return r
	})
}
