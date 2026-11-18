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

// NextWordStart (w) selects from the cursor up to the next word start,
// so the block lands just before that word. Spaces trail the word.
func NextWordStart(buf *text.Buffer, r text.Range) text.Range {
	curs := r.Cursor()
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
