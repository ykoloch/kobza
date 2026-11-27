// Package edit holds verbs: they change the buffer and return the new
// selection. Motions only read it.
package edit

import "github.com/ykoloch/kobza/internal/text"

// Delete cuts the selection; the cursor lands where it started, on what
// moved in from the right.
func Delete(buf *text.Buffer, r text.Range) text.Range {
	buf.Delete(r.From(), r.To())
	return text.Range{Anchor: r.From(), Head: r.From()}
}
