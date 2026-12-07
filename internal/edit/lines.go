package edit

import (
	"strings"
	"unicode"

	"github.com/ykoloch/kobza/internal/text"
)

// lastRealLine is the last line that has text: the empty one after a
// final '\n' is not a line to join onto.
func lastRealLine(buf *text.Buffer) int {
	last := buf.LineCount() - 1
	if last > 0 && len(buf.Line(last)) == 0 {
		last--
	}
	return last
}

// Join is Helix's J: the lines r touches become one, each '\n' and the
// indent after it replaced by one space; a cursor joins its line with the
// next. The comment leader on a joined line is dropped when the first line
// has the same one (comment is its token, "" for none). With selectSpace
// the result selects the spaces put in, else it is a cursor at the first.
func Join(buf *text.Buffer, r text.Range, comment string, selectSpace bool) text.Range {
	first, _ := buf.LineOf(r.From())
	last := first
	if r.To() > r.From() {
		last, _ = buf.LineOf(r.To() - 1)
	}
	if last == first {
		last++
	}
	last = min(last, lastRealLine(buf))
	if last <= first {
		return r
	}

	lead := strings.TrimLeft(string(buf.Line(first)), " \t")
	sameLeader := comment != "" && strings.HasPrefix(lead, comment)

	firstAt, lastEnd := -1, 0
	// bottom to top, so the joins above keep their offsets
	for line := last - 1; line >= first; line-- {
		start := buf.Offset(line, len(buf.Line(line)))
		end := buf.Offset(line+1, 0)
		next := string(buf.Line(line + 1))
		skip := len(next) - len(strings.TrimLeft(next, " \t"))
		rest := next[skip:]
		if sameLeader && strings.HasPrefix(rest, comment) {
			rest = strings.TrimLeft(rest[len(comment):], " \t")
		}
		end += len(next) - len(rest)
		sep := " "
		if rest == "" {
			sep = "" // a blank line adds no space
		}
		buf.Delete(start, end)
		buf.Insert(start, []byte(sep))
		if line == first {
			firstAt = start
		}
		if line == last-1 {
			lastEnd = start + len(sep)
		}
	}
	if selectSpace {
		return text.Range{Anchor: firstAt, Head: lastEnd}
	}
	return text.Range{Anchor: firstAt, Head: firstAt}
}

// MapText replaces the text under the range (a cursor's rune) with f of
// it, keeping it selected.
func MapText(buf *text.Buffer, r text.Range, f func(string) string) text.Range {
	w := r.MinWidth1(buf)
	from, to := w.From(), w.To()
	if from == to {
		return r
	}
	next := f(string(buf.Slice(from, to)))
	buf.Delete(from, to)
	buf.Insert(from, []byte(next))
	if r.Head < r.Anchor {
		return text.Range{Anchor: from + len(next), Head: from}
	}
	return text.Range{Anchor: from, Head: from + len(next)}
}

// SwapCase turns upper to lower and lower to upper.
func SwapCase(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsUpper(r):
			return unicode.ToLower(r)
		case unicode.IsLower(r):
			return unicode.ToUpper(r)
		}
		return r
	}, s)
}

// ExtendToLines is Helix's X: the range grows to take whole lines, each
// with its '\n'.
func ExtendToLines(buf *text.Buffer, r text.Range) text.Range {
	first, _ := buf.LineOf(r.From())
	last := first
	if r.To() > r.From() {
		last, _ = buf.LineOf(r.To() - 1)
	}
	end := buf.Len()
	if last+1 < buf.LineCount() {
		end = buf.Offset(last+1, 0)
	}
	return text.Range{Anchor: buf.Offset(first, 0), Head: end}
}

// ShrinkToLines is Helix's A-x: the range shrinks to the whole lines
// inside it; one with none is left as it is.
func ShrinkToLines(buf *text.Buffer, r text.Range) text.Range {
	from, to := r.From(), r.To()
	line, lo := buf.LineOf(from)
	if lo > 0 {
		from = buf.Offset(line, 0)
		if line+1 < buf.LineCount() {
			from = buf.Offset(line+1, 0)
		} else {
			return r
		}
	}
	if line, lo := buf.LineOf(to); lo > 0 {
		to = buf.Offset(line, 0)
	}
	if from >= to {
		return r
	}
	return text.Range{Anchor: from, Head: to}
}

// BlankLines adds n empty lines above or below the cursor's line; the
// cursor keeps its place in the text.
func BlankLines(buf *text.Buffer, r text.Range, n int, below bool) text.Range {
	line, _ := buf.LineOf(r.Cursor(buf))
	at := buf.Offset(line, 0)
	if below {
		at = buf.Offset(line, len(buf.Line(line)))
	}
	nl := strings.Repeat("\n", n)
	buf.Insert(at, []byte(nl))
	if at <= r.From() {
		return text.Range{Anchor: r.Anchor + n, Head: r.Head + n}
	}
	return r
}
