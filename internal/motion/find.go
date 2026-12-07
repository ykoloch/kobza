package motion

import (
	"unicode/utf8"

	"github.com/ykoloch/kobza/internal/text"
)

// FindChar is Helix's f, t, F and T: select from the cursor to the n-th
// occurrence of ch, forward or back; till stops one rune short of it.
// False, and r as it is, if there are fewer than n.
func FindChar(buf *text.Buffer, r text.Range, ch rune, n int, forward, till bool) (text.Range, bool) {
	curs := r.Cursor(buf)
	n = max(n, 1)
	if forward {
		_, width := buf.RuneAt(min(curs, max(buf.Len()-1, 0)))
		if curs >= buf.Len() {
			return r, false
		}
		count := 0
		for off, c := range buf.Runes(curs + width) {
			if c != ch {
				continue
			}
			if count++; count < n {
				continue
			}
			head := off + utf8.RuneLen(c)
			if till {
				head = off
			}
			return text.Range{Anchor: curs, Head: head}, true
		}
		return r, false
	}
	count := 0
	for off, c := range buf.RunesBack(curs) {
		if c != ch {
			continue
		}
		if count++; count < n {
			continue
		}
		head := off
		if till {
			head = off + utf8.RuneLen(c)
		}
		anchor := curs
		if curs < buf.Len() {
			_, w := buf.RuneAt(curs)
			anchor = curs + w
		}
		return text.Range{Anchor: anchor, Head: head}, true
	}
	return r, false
}

// GotoLine puts the cursor at the start of line n (from 0), clamped to
// the buffer; the empty line after a final '\n' doesn't count.
func GotoLine(buf *text.Buffer, n int) text.Range {
	last := buf.LineCount() - 1
	if last > 0 && len(buf.Line(last)) == 0 {
		last--
	}
	at := buf.Offset(min(max(n, 0), last), 0)
	return text.Range{Anchor: at, Head: at}
}
