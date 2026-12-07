// Package selection holds commands that reshape a multiple selection:
// copy a cursor to the next line, select or split by regex, and so on.
// Unlike motions and verbs they work on a whole text.Selection.
package selection

import (
	"regexp"

	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/view"
)

// Compile builds the regex the prompts take: multi-line, so ^ and $ match
// at every line, like Helix.
func Compile(pattern string) (*regexp.Regexp, error) {
	return regexp.Compile("(?m)" + pattern)
}

// SelectAll is one range over the whole buffer (Helix's %).
func SelectAll(buf *text.Buffer) text.Selection {
	return text.Single(text.Range{Anchor: 0, Head: buf.Len()})
}

// CopyOnLine adds count copies of every range on the lines below (forward)
// or above, at the same screen columns, like Helix's C and Alt-C. A range
// spanning several lines is copied that many lines away; lines too short
// to hold the columns are skipped, and don't count. The copy of the
// primary range becomes the primary one.
func CopyOnLine(buf *text.Buffer, sel text.Selection, forward bool, count int) text.Selection {
	out := clone(sel.Ranges())
	primary := sel.PrimaryIndex()

	for idx, r := range sel.Ranges() {
		isPrimary := idx == sel.PrimaryIndex()
		bare := r.Anchor == r.Head // a bare cursor is copied as a bare cursor
		r = r.MinWidth1(buf)

		// the block cursor and the anchor's rune, whatever the direction
		head, anchor := r.Head, r.Anchor
		switch {
		case r.Anchor < r.Head:
			head = r.Cursor(buf)
		case r.Anchor > r.Head:
			anchor = text.PrevBoundary(buf, r.Anchor)
		}
		headRow, headCol := rowCol(buf, head)
		anchorRow, anchorCol := rowCol(buf, anchor)
		height := max(headRow, anchorRow) - min(headRow, anchorRow) + 1

		copies := 0
		for i := 0; copies < count; i++ {
			shift := (i + 1) * height
			if !forward {
				shift = -shift
			}
			aRow, hRow := max(anchorRow+shift, 0), max(headRow+shift, 0)
			if aRow >= buf.LineCount() || hRow >= buf.LineCount() {
				break
			}
			aOff, aOK := offsetAt(buf, aRow, anchorCol)
			hOff, hOK := offsetAt(buf, hRow, headCol)
			if aOK && hOK {
				dup := text.Range{Anchor: aOff, Head: aOff}.PutCursor(buf, hOff, true)
				if bare {
					dup = text.Range{Anchor: aOff, Head: aOff}
				}
				out = append(out, dup)
				if isPrimary {
					primary = len(out) - 1
				}
				copies++
			}
			if aRow == 0 && hRow == 0 {
				break
			}
		}
	}
	return text.NewSelection(out, primary)
}

func clone(rs []text.Range) []text.Range { return append([]text.Range(nil), rs...) }

// rowCol is the line and the screen column of offset off.
func rowCol(buf *text.Buffer, off int) (row, col int) {
	row, lineOff := buf.LineOf(off)
	return row, view.Column(buf.Line(row), lineOff)
}

// offsetAt is the offset of screen column col on line row; false if the
// line is too short, or the column falls inside a tab.
func offsetAt(buf *text.Buffer, row, col int) (int, bool) {
	line := buf.Line(row)
	lineOff := view.LineOffset(line, col)
	return buf.Offset(row, lineOff), view.Column(line, lineOff) == col
}

// matchable is each range as the text it covers: an empty cursor covers
// the rune under it (Helix keeps every range at least one rune wide).
func matchable(buf *text.Buffer, sel text.Selection) []text.Range {
	out := make([]text.Range, 0, sel.Len())
	for _, r := range sel.Ranges() {
		w := r.MinWidth1(buf)
		out = append(out, text.Range{Anchor: w.From(), Head: w.To()})
	}
	return out
}

// SelectMatches replaces every range with the regex's matches inside it
// (Helix's s). False when nothing matched.
func SelectMatches(buf *text.Buffer, sel text.Selection, re *regexp.Regexp) (text.Selection, bool) {
	var out []text.Range
	for _, r := range matchable(buf, sel) {
		for _, m := range re.FindAllIndex(buf.Slice(r.From(), r.To()), -1) {
			start, end := r.From()+m[0], r.From()+m[1]
			// an anchor like $ matches right after the range: not inside it
			if start == end && start == r.To() {
				continue
			}
			out = append(out, text.Range{Anchor: start, Head: end})
		}
	}
	if len(out) == 0 {
		return sel, false
	}
	return text.NewSelection(out, 0), true
}

// SplitMatches cuts every range at the regex's matches, dropping them
// (Helix's S): what is between them becomes the ranges.
func SplitMatches(buf *text.Buffer, sel text.Selection, re *regexp.Regexp) text.Selection {
	var out []text.Range
	for _, r := range matchable(buf, sel) {
		start := r.From()
		for _, m := range re.FindAllIndex(buf.Slice(r.From(), r.To()), -1) {
			out = append(out, text.Range{Anchor: start, Head: r.From() + m[0]})
			start = r.From() + m[1]
		}
		if start < r.To() {
			out = append(out, text.Range{Anchor: start, Head: r.To()})
		}
	}
	return text.NewSelection(out, 0)
}

// SplitNewline makes every range into one range per line, the '\n' left
// out (Helix's Alt-s).
func SplitNewline(buf *text.Buffer, sel text.Selection) text.Selection {
	var out []text.Range
	for _, r := range matchable(buf, sel) {
		start := r.From()
		for off, ch := range buf.Runes(r.From()) {
			if off >= r.To() {
				break
			}
			if ch == '\n' {
				out = append(out, text.Range{Anchor: start, Head: off})
				start = off + 1
			}
		}
		if start < r.To() {
			out = append(out, text.Range{Anchor: start, Head: r.To()})
		}
	}
	return text.NewSelection(out, 0)
}

// KeepMatches keeps the ranges whose text the regex matches, or with
// remove those it doesn't (Helix's K and Alt-K). False when none is left.
func KeepMatches(buf *text.Buffer, sel text.Selection, re *regexp.Regexp, remove bool) (text.Selection, bool) {
	var out []text.Range
	for _, r := range matchable(buf, sel) {
		if re.Match(buf.Slice(r.From(), r.To())) != remove {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return sel, false
	}
	return text.NewSelection(out, 0), true
}
