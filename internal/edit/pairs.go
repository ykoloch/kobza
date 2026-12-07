package edit

import (
	"unicode"
	"unicode/utf8"

	"github.com/ykoloch/kobza/internal/text"
)

// pairs are the brackets and quotes typed in pairs, Helix's defaults.
var pairs = map[rune]rune{'(': ')', '{': '}', '[': ']', '\'': '\'', '"': '"', '`': '`'}

func isCloser(r rune) bool {
	for _, c := range pairs {
		if c == r {
			return true
		}
	}
	return false
}

func runeAt(buf *text.Buffer, off int) (rune, int) {
	if off >= buf.Len() {
		return 0, 0
	}
	return utf8.DecodeRune(buf.Slice(off, min(off+utf8.UTFMax, buf.Len())))
}

func runeBefore(buf *text.Buffer, off int) rune {
	for _, r := range buf.RunesBack(off) {
		return r
	}
	return 0
}

func wordy(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// TypePair types ch at the cursor the way Helix's auto-pairs do: an
// opener brings its closer along with the cursor between them, a closer
// typed before itself steps over it. Quotes are not paired after a word
// character (the apostrophe of "don't"), and an opener is only paired
// before a space, a closer or the end.
func TypePair(buf *text.Buffer, r text.Range, ch rune) text.Range {
	next, size := runeAt(buf, r.Head)
	if isCloser(ch) && next == ch {
		at := r.Head + size
		return text.Range{Anchor: at, Head: at}
	}
	closer, ok := pairs[ch]
	if ok {
		blankAfter := size == 0 || unicode.IsSpace(next) || isCloser(next)
		quote := closer == ch
		if blankAfter && !(quote && wordy(runeBefore(buf, r.Head))) {
			at := Insert(buf, r, string(ch)+string(closer)).Head - len(string(closer))
			return text.Range{Anchor: at, Head: at}
		}
	}
	return Insert(buf, r, string(ch))
}

// BackspacePair is Backspace that also cuts the closer when the cursor is
// between an opener and its closer: "(|)" becomes "|".
func BackspacePair(buf *text.Buffer, r text.Range) text.Range {
	prev := runeBefore(buf, r.Head)
	next, size := runeAt(buf, r.Head)
	if closer, ok := pairs[prev]; ok && size > 0 && next == closer {
		buf.Delete(r.Head, r.Head+size)
	}
	return Backspace(buf, r)
}
