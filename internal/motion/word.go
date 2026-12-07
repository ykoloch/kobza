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

// classOfLong is classOf with words and punctuation one class: a long
// word (W, B, E) is whatever lies between spaces.
func classOfLong(r rune) class {
	if c := classOf(r); c != punct {
		return c
	}
	return word
}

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
func isWordStart(prev, next rune) bool { return wordStartBy(classOf)(prev, next) }

func wordStartBy(cl func(rune) class) func(prev, next rune) bool {
	return func(prev, next rune) bool { return cl(prev) != cl(next) && cl(next) != space }
}

// isWordEdge reports whether last is a word's edge in the scan direction:
// the end for e, the start for b. beyond is the rune past it.
// Spaces and line ends are no edge, except right next to a line end.
func isWordEdge(last, beyond rune) bool { return wordEdgeBy(classOf)(last, beyond) }

func wordEdgeBy(cl func(rune) class) func(last, beyond rune) bool {
	return func(last, beyond rune) bool {
		lc, bc := cl(last), cl(beyond)
		return lc != bc && (lc != space && lc != eol || bc == eol)
	}
}

// NextLongWordStart (W) is NextWordStart over long words.
func NextLongWordStart(buf *text.Buffer, r text.Range) text.Range {
	return nextObject(buf, r, wordStartBy(classOfLong))
}

// NextLongWordEnd (E) is NextWordEnd over long words.
func NextLongWordEnd(buf *text.Buffer, r text.Range) text.Range {
	return nextObject(buf, r, wordEdgeBy(classOfLong))
}

// PrevLongWordStart (B) is PrevWordStart over long words.
func PrevLongWordStart(buf *text.Buffer, r text.Range) text.Range {
	return prevObject(buf, r, wordEdgeBy(classOfLong))
}

// NextWordStart (w) selects from the cursor up to the next word start,
// so the block lands just before that word. Spaces trail the word.
func NextWordStart(buf *text.Buffer, r text.Range) text.Range {
	return nextObject(buf, r, isWordStart)
}

// NextWordEnd (e) selects from the cursor to the end of the word,
// so the block lands on its last rune. Spaces lead the word.
func NextWordEnd(buf *text.Buffer, r text.Range) text.Range {
	return nextObject(buf, r, isWordEdge)
}

// nextObject selects from the cursor forward up to the first rune where
// stop(prev, next) holds, skipping newlines and a boundary right at the cursor.
func nextObject(buf *text.Buffer, r text.Range, stop func(prev, next rune) bool) text.Range {
	curs := r.Cursor(buf)
	if curs >= buf.Len() {
		return text.Range{Anchor: curs, Head: curs}
	}
	prev, width := buf.RuneAt(curs)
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
		if stop(prev, next) {
			if off != start {
				head = off
				break
			}
			// a boundary right at start: the cursor sat on its own
			// object's edge, so the new object starts past it
			anchor = off
		}
		prev = next
	}

	return text.Range{Anchor: anchor, Head: head}
}

// PrevWordStart (b) selects from the cursor back to the start of the word
// before it, as a backward range: Head sits on the word start.
func PrevWordStart(buf *text.Buffer, r text.Range) text.Range {
	return prevObject(buf, r, isWordEdge)
}

func prevObject(buf *text.Buffer, r text.Range, edge func(last, beyond rune) bool) text.Range {
	curs := r.Cursor(buf)
	if curs == 0 {
		return text.Range{}
	}
	// past the end acts like a line end: the object starts at the cursor
	prev, anchor, head := '\n', curs, curs
	if curs < buf.Len() {
		var width int
		prev, width = buf.RuneAt(curs)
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
		if edge(prev, next) {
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
