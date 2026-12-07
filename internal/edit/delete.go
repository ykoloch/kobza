package edit

import (
	"unicode"

	"github.com/ykoloch/kobza/internal/text"
)

func cursorAt(off int) text.Range { return text.Range{Anchor: off, Head: off} }

// kind sorts runes for word deletion: blanks, words, anything else.
func kind(r rune) int {
	switch {
	case r == '\n':
		return 3
	case unicode.IsSpace(r):
		return 0
	case wordy(r):
		return 1
	}
	return 2
}

// DeleteForward cuts the rune after the cursor (Delete, C-d in insert).
func DeleteForward(buf *text.Buffer, r text.Range) text.Range {
	if _, w := runeAt(buf, r.Head); w > 0 {
		buf.Delete(r.Head, r.Head+w)
	}
	return cursorAt(r.Head)
}

// DeleteWordBack cuts back to the start of the word before the cursor,
// blanks before it too (C-w in insert); at a line start, the newline.
func DeleteWordBack(buf *text.Buffer, r text.Range) text.Range {
	start := r.Head
	if runeBefore(buf, start) == '\n' {
		buf.Delete(start-1, start)
		return cursorAt(start - 1)
	}
	// the blanks first, then the word or the punctuation before them
	for o, c := range buf.RunesBack(start) {
		if kind(c) != 0 {
			break
		}
		start = o
	}
	if c := runeBefore(buf, start); kind(c) == 1 || kind(c) == 2 {
		start = wordBack(buf, start)
	}
	buf.Delete(start, r.Head)
	return cursorAt(start)
}

// wordBack is where the run of runes like the one before off begins.
func wordBack(buf *text.Buffer, off int) int {
	k := kind(runeBefore(buf, off))
	start := off
	for o, c := range buf.RunesBack(off) {
		if kind(c) != k {
			break
		}
		start = o
	}
	return start
}

// DeleteWordForward cuts to the end of the word after the cursor, the
// blanks before it too (A-d in insert).
func DeleteWordForward(buf *text.Buffer, r text.Range) text.Range {
	end := r.Head
	for off, c := range buf.Runes(r.Head) {
		if kind(c) != 0 {
			break
		}
		_, w := runeAt(buf, off)
		end = off + w
	}
	if next, _ := runeAt(buf, end); next != 0 && kind(next) != 3 {
		k := kind(next)
		for off, c := range buf.Runes(end) {
			if kind(c) != k {
				break
			}
			_, w := runeAt(buf, off)
			end = off + w
		}
	} else if end == r.Head && next == '\n' {
		end++
	}
	buf.Delete(r.Head, end)
	return cursorAt(r.Head)
}

// DeleteToLineStart cuts back to the line's start (C-u in insert); on the
// start itself, the newline before it.
func DeleteToLineStart(buf *text.Buffer, r text.Range) text.Range {
	line, lo := buf.LineOf(r.Head)
	start := buf.Offset(line, 0)
	if lo == 0 && start > 0 {
		start--
	}
	buf.Delete(start, r.Head)
	return cursorAt(start)
}

// DeleteToLineEnd cuts to the line's end (C-k in insert); at the end
// itself, the newline after it.
func DeleteToLineEnd(buf *text.Buffer, r text.Range) text.Range {
	line, _ := buf.LineOf(r.Head)
	end := buf.Offset(line, len(buf.Line(line)))
	if end == r.Head && end < buf.Len() {
		end++
	}
	buf.Delete(r.Head, end)
	return cursorAt(r.Head)
}
