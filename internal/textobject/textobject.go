// Package textobject selects the thing around the cursor: the text inside
// or around a pair of brackets or quotes, a word. Like Helix's mi and ma.
package textobject

import (
	"unicode"

	"github.com/ykoloch/kobza/internal/text"
)

// pairs maps either char of a pair to the pair; quotes pair with themselves.
var pairs = func() map[rune][2]rune {
	m := map[rune][2]rune{}
	for _, p := range [][2]rune{
		{'(', ')'}, {'{', '}'}, {'[', ']'}, {'<', '>'},
		{'‘', '’'}, {'“', '”'}, {'«', '»'},
		{'"', '"'}, {'\'', '\''}, {'`', '`'},
	} {
		m[p[0]], m[p[1]] = p, p
	}
	return m
}()

// brackets are the pairs that nest: m looks for the closest of these.
var brackets = [][2]rune{{'(', ')'}, {'{', '}'}, {'[', ']'}, {'<', '>'}}

// IsPairChar reports whether ch names a pair: either of its chars does.
func IsPairChar(ch rune) bool {
	_, ok := pairs[ch]
	return ok
}

// Pair selects what is inside the pair ch names (around: with the pair's
// own chars too), the count-th one counting outward from the cursor. False
// leaves r as it is: no such pair around the cursor.
func Pair(buf *text.Buffer, r text.Range, ch rune, around bool, count int) (text.Range, bool) {
	p, ok := pairs[ch]
	if !ok {
		return r, false
	}
	open, close, ok := find(buf, p[0], p[1], r.Cursor(buf), count)
	if !ok {
		return r, false
	}
	return pairRange(buf, r, open, close, around), true
}

// Closest is Pair for whichever bracket pair is closest around the cursor
// (Helix's mim, mam); a count goes outward, one enclosing pair per step.
func Closest(buf *text.Buffer, r text.Range, around bool, count int) (text.Range, bool) {
	pos := r.Cursor(buf)
	var open, close int
	for i := range count {
		var ok bool
		// the cursor on an opener is that pair only for the first step
		open, close, ok = closestBrackets(buf, pos, i == 0)
		if !ok {
			return r, false
		}
		pos = open
	}
	return pairRange(buf, r, open, close, around), true
}

// closestBrackets finds the innermost bracket pair whose chars enclose
// pos: the nearest opener to the left that nothing closes before pos.
// onOpener lets a cursor standing on an opener be that pair's opener.
func closestBrackets(buf *text.Buffer, pos int, onOpener bool) (open, close int, ok bool) {
	if ch, _ := buf.RuneAt(pos); onOpener && isOpener(ch) {
		if c, ok := scanForward(buf, pos, ch, closerOf(ch)); ok {
			return pos, c, true
		}
	}
	var stack []rune
	for off, ch := range buf.RunesBack(pos) {
		switch {
		case isCloser(ch):
			stack = append(stack, ch)
		case isOpener(ch):
			if n := len(stack); n > 0 && stack[n-1] == closerOf(ch) {
				stack = stack[:n-1]
				continue
			}
			if c, ok := scanForward(buf, off, ch, closerOf(ch)); ok && c >= pos {
				return off, c, true
			}
		}
	}
	return 0, 0, false
}

func isOpener(ch rune) bool {
	for _, b := range brackets {
		if b[0] == ch {
			return true
		}
	}
	return false
}

func isCloser(ch rune) bool {
	for _, b := range brackets {
		if b[1] == ch {
			return true
		}
	}
	return false
}

func closerOf(open rune) rune {
	for _, b := range brackets {
		if b[0] == open {
			return b[1]
		}
	}
	return 0
}

// pairRange builds the selection from the pair's offsets, keeping r's
// direction. Head is exclusive.
func pairRange(buf *text.Buffer, r text.Range, open, close int, around bool) text.Range {
	_, ow := buf.RuneAt(open)
	_, cw := buf.RuneAt(close)
	from, to := open+ow, close
	if around {
		from, to = open, close+cw
	}
	if r.Anchor > r.Head {
		return text.Range{Anchor: to, Head: from}
	}
	return text.Range{Anchor: from, Head: to}
}

// find locates the count-th pair of open and close around pos. When the
// cursor sits on one of the chars it is that char of the pair.
func find(buf *text.Buffer, open, close rune, pos, count int) (int, int, bool) {
	if buf.Len() < 2 {
		return 0, 0, false
	}
	cur, _ := buf.RuneAt(pos)

	if open == close {
		if cur == open {
			return onQuote(buf, open, pos)
		}
		o, ok1 := nthChar(buf, open, pos, count, false)
		c, ok2 := nthChar(buf, close, pos, count, true)
		return o, c, ok1 && ok2
	}

	o, ok1 := nthOpen(buf, open, close, pos, count)
	c, ok2 := nthClose(buf, open, close, pos, count)
	return o, c, ok1 && ok2
}

// onQuote handles the cursor standing on a quote, which could open or close
// the pair: it opens when an even number of the same quote precede it on
// its line.
func onQuote(buf *text.Buffer, q rune, pos int) (int, int, bool) {
	line, lineOff := buf.LineOf(pos)
	before := 0
	for _, ch := range string(buf.Line(line)[:lineOff]) {
		if ch == q {
			before++
		}
	}
	if before%2 == 0 {
		c, ok := nthChar(buf, q, pos, 1, true)
		return pos, c, ok
	}
	o, ok := nthChar(buf, q, pos, 1, false)
	return o, pos, ok
}

// nthChar is the offset of the n-th ch after pos (forward) or before it.
func nthChar(buf *text.Buffer, ch rune, pos, n int, forward bool) (int, bool) {
	if forward {
		_, w := buf.RuneAt(pos)
		for off, c := range buf.Runes(pos + w) {
			if c == ch {
				if n--; n == 0 {
					return off, true
				}
			}
		}
		return 0, false
	}
	for off, c := range buf.RunesBack(pos) {
		if c == ch {
			if n--; n == 0 {
				return off, true
			}
		}
	}
	return 0, false
}

// nthOpen walks left from pos to the n-th opener that isn't closed again
// before pos; a cursor on the opener is that opener.
func nthOpen(buf *text.Buffer, open, close rune, pos, n int) (int, bool) {
	if cur, _ := buf.RuneAt(pos); cur == open {
		return pos, true
	}
	depth := 0
	for off, c := range buf.RunesBack(pos) {
		switch c {
		case close:
			depth++
		case open:
			if depth > 0 {
				depth--
				continue
			}
			if n--; n == 0 {
				return off, true
			}
		}
	}
	return 0, false
}

// nthClose walks right from pos to the n-th closer that has no opener
// after pos; a cursor on the closer is that closer.
func nthClose(buf *text.Buffer, open, close rune, pos, n int) (int, bool) {
	if cur, _ := buf.RuneAt(pos); cur == close {
		return pos, true
	}
	_, w := buf.RuneAt(pos)
	depth := 0
	for off, c := range buf.Runes(pos + w) {
		switch c {
		case open:
			depth++
		case close:
			if depth > 0 {
				depth--
				continue
			}
			if n--; n == 0 {
				return off, true
			}
		}
	}
	return 0, false
}

// scanForward finds the closer matching the opener at off.
func scanForward(buf *text.Buffer, off int, open, close rune) (int, bool) {
	_, w := buf.RuneAt(off)
	depth := 0
	for o, c := range buf.Runes(off + w) {
		switch c {
		case open:
			depth++
		case close:
			if depth == 0 {
				return o, true
			}
			depth--
		}
	}
	return 0, false
}

type category int

const (
	catWord category = iota
	catPunct
	catSpace
	catEOL
)

func categorize(ch rune) category {
	switch {
	case ch == '\n' || ch == '\r':
		return catEOL
	case unicode.IsSpace(ch):
		return catSpace
	case ch == '_' || unicode.IsLetter(ch) || unicode.IsDigit(ch):
		return catWord
	}
	return catPunct
}

// Word selects the word under the cursor; around adds the whitespace after
// it, or before it when there is none after. long makes a WORD: only
// whitespace ends it. On whitespace it selects nothing (the cursor).
func Word(buf *text.Buffer, r text.Range, around, long bool) text.Range {
	pos := r.Cursor(buf)
	start := boundaryBack(buf, pos, long)
	end := pos
	if ch, w := buf.RuneAt(pos); w > 0 && categorize(ch) != catSpace && categorize(ch) != catEOL {
		end = boundaryForward(buf, pos+w, long)
	}
	if start == end {
		return text.Range{Anchor: start, Head: end}
	}
	if around {
		if e := skipBlanks(buf, end); e > end {
			end = e
		} else {
			start = skipBlanksBack(buf, start)
		}
	}
	if r.Anchor > r.Head {
		return text.Range{Anchor: end, Head: start}
	}
	return text.Range{Anchor: start, Head: end}
}

func boundaryBack(buf *text.Buffer, pos int, long bool) int {
	prev := catSpace
	if ch, w := buf.RuneAt(pos); w > 0 {
		prev = categorize(ch)
	}
	for off, ch := range buf.RunesBack(pos) {
		c := categorize(ch)
		if c == catSpace || c == catEOL {
			return pos
		}
		if !long && c != prev && pos != 0 && pos != buf.Len() {
			return pos
		}
		pos, prev = off, c
	}
	return pos
}

func boundaryForward(buf *text.Buffer, pos int, long bool) int {
	prev := catSpace
	if pos > 0 {
		for _, ch := range buf.RunesBack(pos) {
			prev = categorize(ch)
			break
		}
	}
	for off, ch := range buf.Runes(pos) {
		c := categorize(ch)
		if c == catSpace || c == catEOL {
			return pos
		}
		if !long && c != prev && pos != 0 && pos != buf.Len() {
			return pos
		}
		_, w := buf.RuneAt(off)
		pos, prev = off+w, c
	}
	return pos
}

// skipBlanks is the offset after the spaces and tabs from pos on.
func skipBlanks(buf *text.Buffer, pos int) int {
	for off, ch := range buf.Runes(pos) {
		if ch != ' ' && ch != '\t' {
			return off
		}
	}
	return buf.Len()
}

// skipBlanksBack is the offset of the first of the spaces and tabs
// before pos.
func skipBlanksBack(buf *text.Buffer, pos int) int {
	for off, ch := range buf.RunesBack(pos) {
		if ch != ' ' && ch != '\t' {
			return pos
		}
		pos = off
	}
	return pos
}

// PairOf is the opening and closing char of the pair either of them names.
func PairOf(ch rune) (open, close rune, ok bool) {
	p, ok := pairs[ch]
	return p[0], p[1], ok
}
