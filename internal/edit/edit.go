// Package edit holds verbs: they change the buffer and return the new
// selection. Motions only read it.
package edit

import (
	"strings"
	"unicode/utf8"

	"github.com/ykoloch/kobza/internal/text"
)

// Delete cuts the selection, or the rune under an empty one's cursor; the
// cursor lands where the cut started, on what moved in from the right.
func Delete(buf *text.Buffer, r text.Range) text.Range {
	r = r.MinWidth1(buf)
	buf.Delete(r.From(), r.To())
	return text.Range{Anchor: r.From(), Head: r.From()}
}

// Replace swaps every rune of the selection (the one under an empty
// selection's cursor) for with; the selection keeps its rune count and
// direction, an empty one stays an empty cursor. Nothing under the cursor
// at EOF: no-op.
func Replace(buf *text.Buffer, r text.Range, with string) text.Range {
	w := r.MinWidth1(buf)
	from, to := w.From(), w.To()
	if from == to {
		return r
	}
	s := strings.Repeat(with, utf8.RuneCount(buf.Slice(from, to)))
	buf.Delete(from, to)
	buf.Insert(from, []byte(s))

	end := from + len(s)
	switch {
	case r.Anchor == r.Head:
		return text.Range{Anchor: from, Head: from}
	case r.Anchor < r.Head:
		return text.Range{Anchor: from, Head: end}
	}
	return text.Range{Anchor: end, Head: from}
}

// Insert puts s before the cursor; the cursor lands right after s, moved
// by its length in bytes, so the next rune typed follows it.
func Insert(buf *text.Buffer, r text.Range, s string) text.Range {
	b := []byte(s)
	pos := r.Head
	end := pos + len(b)
	buf.Insert(pos, b)
	return text.Range{Anchor: end, Head: end}
}

// Backspace cuts the rune before the cursor, all of its bytes, and steps
// the cursor back to where it started; at the start of the buffer, no-op.
func Backspace(buf *text.Buffer, r text.Range) text.Range {
	end := r.Head
	start := end
	for off := range buf.RunesBack(end) {
		start = off
		break
	}
	buf.Delete(start, end)
	return text.Range{Anchor: start, Head: start}
}

// OpenBelow starts a new line after the block cursor's line, indented
// like it, and puts the cursor at the new line's end (Vim's o).
func OpenBelow(buf *text.Buffer, r text.Range) text.Range {
	line, _ := buf.LineOf(r.Cursor(buf))
	content := buf.Line(line)
	end := buf.Offset(line, len(content))
	return Insert(buf, text.Range{Anchor: end, Head: end}, "\n"+indent(content))
}

// OpenAbove starts a new line before the block cursor's line, indented
// like it, and puts the cursor at the new line's end (Vim's O).
func OpenAbove(buf *text.Buffer, r text.Range) text.Range {
	line, _ := buf.LineOf(r.Cursor(buf))
	ind := indent(buf.Line(line))
	start := buf.Offset(line, 0)
	buf.Insert(start, []byte(ind+"\n"))
	pos := start + len(ind)
	return text.Range{Anchor: pos, Head: pos}
}

// indent returns the leading spaces and tabs of line.
func indent(line []byte) string {
	n := 0
	for n < len(line) && (line[n] == ' ' || line[n] == '\t') {
		n++
	}
	return string(line[:n])
}
