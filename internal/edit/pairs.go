package edit

import (
	"bytes"
	"strings"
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
func TypePair(buf *text.Buffer, r text.Range, ch rune, unit string) text.Range {
	next, size := runeAt(buf, r.Head)
	if isCloser(ch) && next == ch {
		at := r.Head + size
		return text.Range{Anchor: at, Head: at}
	}
	// a bracket closed on an indent-only line goes back one level
	if (ch == ')' || ch == '}' || ch == ']') && unit != "" {
		r = dedent(buf, r, unit)
	}
	closer, ok := pairs[ch]
	if ok {
		blankAfter := size == 0 || unicode.IsSpace(next) || isCloser(next)
		quote := closer == ch
		if blankAfter && (!quote || !wordy(runeBefore(buf, r.Head))) {
			at := Insert(buf, r, string(ch)+string(closer)).Head - len(string(closer))
			return text.Range{Anchor: at, Head: at}
		}
	}
	return Insert(buf, r, string(ch))
}

// dedent takes one indent unit off a line that has only blanks before
// the cursor, and returns the cursor where it moved.
func dedent(buf *text.Buffer, r text.Range, unit string) text.Range {
	line, lo := buf.LineOf(r.Head)
	before := buf.Line(line)[:lo]
	if lo == 0 || len(indent(before)) != lo {
		return r
	}
	n := 1
	if strings.HasSuffix(string(before), unit) {
		n = len(unit)
	}
	start := r.Head - n
	buf.Delete(start, r.Head)
	return text.Range{Anchor: start, Head: start}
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

// IndentStyle is what a language's next line is indented by.
type IndentStyle struct {
	Unit  string // one level: "\t" or spaces
	Colon bool   // a line ending in ':' opens a block (Python, YAML)
}

// deeper reports whether the line, as typed so far, asks for its next line
// to be one level deeper: it ends in an opening bracket, or in a ':' that
// opens a block, or is a "case x:" / "default:" label.
func (st IndentStyle) deeper(line []byte) bool {
	t := bytes.TrimRight(line, " \t")
	if len(t) == 0 {
		return false
	}
	switch t[len(t)-1] {
	case '{', '(', '[':
		return true
	case ':':
		head := bytes.TrimLeft(t, " \t")
		return st.Colon || bytes.HasPrefix(head, []byte("case ")) || string(head) == "default:"
	}
	return false
}

// NewlineIn is Enter in insert: a new line indented like the current one,
// one level deeper where the line asks for it; between a bracket and its
// closer the closer drops to a line of its own, the cursor on the line
// between: "{|}" becomes "{", "\t|", "}".
func NewlineIn(buf *text.Buffer, r text.Range, st IndentStyle) text.Range {
	line, lo := buf.LineOf(r.Head)
	ind := indent(buf.Line(line))
	ind = ind[:min(len(ind), lo)]
	before := buf.Line(line)[:lo]
	if !st.deeper(before) {
		return Insert(buf, r, "\n"+ind)
	}
	prev := runeBefore(buf, r.Head)
	if closer, ok := pairs[prev]; ok && prev != closer {
		if next, _ := runeAt(buf, r.Head); next == closer {
			at := Insert(buf, r, "\n"+ind+st.Unit+"\n"+ind).Head
			mid := at - len(ind) - 1
			return text.Range{Anchor: mid, Head: mid}
		}
	}
	return Insert(buf, r, "\n"+ind+st.Unit)
}

// Newline is NewlineIn for brackets only.
func Newline(buf *text.Buffer, r text.Range, unit string) text.Range {
	return NewlineIn(buf, r, IndentStyle{Unit: unit})
}

// OpenBelowIn is OpenBelow with the next level after a line that opens a
// block (o in Go after "func f() {").
func OpenBelowIn(buf *text.Buffer, r text.Range, st IndentStyle) text.Range {
	line, _ := buf.LineOf(r.Cursor(buf))
	content := buf.Line(line)
	end := buf.Offset(line, len(content))
	ind := indent(content)
	if st.deeper(content) {
		ind += st.Unit
	}
	return Insert(buf, text.Range{Anchor: end, Head: end}, "\n"+ind)
}
