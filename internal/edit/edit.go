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
