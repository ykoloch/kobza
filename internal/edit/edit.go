// Package edit holds verbs: they change the buffer and return the new
// selection. Motions only read it.
package edit

import "github.com/ykoloch/kobza/internal/text"

// Delete cuts the selection, or the rune under an empty one's cursor; the
// cursor lands where the cut started, on what moved in from the right.
func Delete(buf *text.Buffer, r text.Range) text.Range {
	r = r.MinWidth1(buf)
	buf.Delete(r.From(), r.To())
	return text.Range{Anchor: r.From(), Head: r.From()}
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
