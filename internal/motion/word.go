package motion

import (
	"unicode"

	"github.com/ykoloch/kobza/internal/text"
)

// class is rune's category for word motion.
type class int

const (
	space class = iota
	eol
	word
	punct
)

// classOf returns class of the rune r.
func classOf(r rune) class {
	switch {
	case r == '\n':
		return eol
	case unicode.IsSpace(r):
		return space
	case unicode.IsDigit(r), unicode.IsLetter(r), r == '_':
		return word
	}
	return punct
}

// isWordStart reports whether an objects starts at next after prev:
// the class changes and next isn't space, which trails the word before.
func isWordStart(prev, next rune) bool {
	return classOf(prev) != classOf(next) && classOf(next) != space
}

// isPrevWordStart reports whether a word starts at right when left precedes it.
// Spaces and line ends don't start one, except right after a line end.
func isPrevWordStart(right, left rune) bool {
	rc, lc := classOf(right), classOf(left)
	return rc != lc && (rc != space && rc != eol || lc == eol)
}

// NextWordStart (w) selects from the cursor up to the next word start,
// so the block lands just before that word. Spaces trail the word.
func NextWordStart(buf *text.Buffer, r text.Range) text.Range {
	curs := r.Cursor(buf)
	if curs >= buf.Len() {
		return text.Range{Anchor: curs, Head: curs}
	}
	prev, width := runeAt(buf, curs)
	start := curs + width
	anchor := curs

	for off, next := range buf.Runes(start) {
		if next != '\n' {
			break
		}
		prev = '\n'
		start = off + 1
	}
	if prev == '\n' {
		anchor = start
	}

	// no boundary ahead: the object runs to the end of the buffer
	head := buf.Len()
	for off, next := range buf.Runes(start) {
		if isWordStart(prev, next) {
			if off != start {
				head = off
				break
			}
			// a boundary right at start: the cursor sat on a lone space
			// or punct, so the object starts at the next one
			anchor = off
		}
		prev = next
	}

	return text.Range{Anchor: anchor, Head: head}
}

// PrevWordStart (b) selects from the cursor back to the start of the word
// before it, as a backward range: Head sits on the word start.
func PrevWordStart(buf *text.Buffer, r text.Range) text.Range {
	curs := r.Cursor(buf)
	if curs == 0 {
		return text.Range{}
	}
	// past the end acts like a line end: the object starts at the cursor
	prev, anchor, head := '\n', curs, curs
	if curs < buf.Len() {
		var width int
		prev, width = runeAt(buf, curs)
		anchor = curs + width
	}

	for off, next := range buf.RunesBack(head) {
		if next != '\n' {
			break
		}
		prev = '\n'
		head = off
	}
	if prev == '\n' {
		anchor = head
	}

	// no boundary behind: the object runs to the start of the buffer
	start := head
	for off, next := range buf.RunesBack(start) {
		if isPrevWordStart(prev, next) {
			if head != start {
				break
			}
			// a boundary right at start: the cursor sat on a word start,
			// so the object is the word before
			anchor = head
		}
		prev = next
		head = off
	}

	return text.Range{Anchor: anchor, Head: head}
}
