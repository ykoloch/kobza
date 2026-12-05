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
	end := len(b)
	buf.Insert(pos, b)
	return text.Range{Anchor: pos + end, Head: pos + end}
}
