package motion

import (
	"unicode/utf8"

	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/view"
)

// Motion maps a selection to a new one.
type Motion func(buf *text.Buffer, r text.Range) text.Range

// Repeat applies m n times, each step from the previous one's range;
// n <= 0 leaves r as it is.
func Repeat(m Motion, buf *text.Buffer, r text.Range, n int) text.Range {
	if n <= 0 {
		return r
	}
	for range n {
		r = m(buf, r)
	}
	return r
}

// Span applies m n times and selects the whole way: the first step's
// Anchor to the last step's Head. n <= 0 leaves r as it is.
func Span(m Motion, buf *text.Buffer, r text.Range, n int) text.Range {
	if n <= 0 {
		return r
	}
	first := m(buf, r)
	last := Repeat(m, buf, first, n-1)
	return text.Range{Head: last.Head, Anchor: first.Anchor}
}

// Extend applies m n times and puts the cursor where it lands, keeping
// the anchor: Select mode's way of moving. The goal column of vertical
// motions carries over. n <= 0 leaves r as it is.
func Extend(m Motion, buf *text.Buffer, r text.Range, n int) text.Range {
	if n <= 0 {
		return r
	}
	moved := Repeat(m, buf, r, n)
	out := r.PutCursor(buf, moved.Cursor(buf), true)
	out.GoalCol, out.HasGoal = moved.GoalCol, moved.HasGoal
	return out
}

// Deselect drops the selection and keeps the cursor where the block was
// (Helix's ';'), whatever the direction.
func Deselect(buf *text.Buffer, r text.Range) text.Range {
	c := r.Cursor(buf)
	return text.Range{Anchor: c, Head: c}
}

// Right moves the cursor one rune forward, across line ends,
// and collapses the range.
func Right(buf *text.Buffer, r text.Range) text.Range {
	curs := r.Cursor(buf)
	bufLen := buf.Len()
	if curs >= bufLen {
		return text.Range{Anchor: bufLen, Head: bufLen}
	}
	_, width := buf.RuneAt(curs)

	return text.Range{Anchor: curs + width, Head: curs + width}
}

// Left moves the cursor one rune backward, across line ends,
// and collapses the range.
func Left(buf *text.Buffer, r text.Range) text.Range {
	curs := r.Cursor(buf)
	if curs <= 0 {
		return text.Range{Anchor: 0, Head: 0}
	}

	_, width := runeBefore(buf, curs)

	return text.Range{Anchor: curs - width, Head: curs - width}
}

// Down moves the cursor to the same screen column on the next line,
// clamped to that line's end, and collapses the range.
// On the last line it stays put.
func Down(buf *text.Buffer, r text.Range) text.Range {
	return vertical(buf, r, 1)
}

// Up moves the cursor to the same screen column on the upper line,
// clamped to that line's end, and collapses the range.
// On the first line it stays put.
func Up(buf *text.Buffer, r text.Range) text.Range {
	return vertical(buf, r, -1)
}

// vertical moves the cursor delta lines (negative is up) and collapses
// the range. It aims for r's goal column if it has one, otherwise the
// cursor's current screen column, clamped to the target line's end, and
// keeps that column as the goal of the returned range. If the target
// line is outside the buffer, it stays put and keeps r's goal as is.
func vertical(buf *text.Buffer, r text.Range, delta int) text.Range {
	lineNum, _ := buf.LineOf(r.Cursor(buf))
	return VerticalTo(buf, r, lineNum+delta)
}

// VerticalTo is vertical to a given line: for movement that skips lines,
// like folded ones.
func VerticalTo(buf *text.Buffer, r text.Range, target int) text.Range {
	curs := r.Cursor(buf)
	lineNum, lineOff := buf.LineOf(curs)
	if target < 0 || target >= buf.LineCount() {
		return text.Range{Anchor: curs, Head: curs, GoalCol: r.GoalCol, HasGoal: r.HasGoal}
	}

	lineContent := buf.Line(lineNum)
	var col int
	if r.HasGoal {
		col = r.GoalCol
	} else {
		col = view.Column(lineContent, lineOff)
	}

	targetLineContent := buf.Line(target)
	targetLineOff := view.LineOffset(targetLineContent, col)
	offset := buf.Offset(target, targetLineOff)
	return text.Range{Anchor: offset, Head: offset, GoalCol: col, HasGoal: true}
}

// Visual is vertical for text on the screen: a row down or up, which for a
// wrapped line is a part of it. The goal column is a column of the row.
func Visual(l view.Layout, r text.Range, dir int) text.Range {
	curs := r.Cursor(l.Buf)
	pos, _ := l.RowOf(curs)
	target, ok := l.Step(pos, dir)
	if !ok {
		return text.Range{Anchor: curs, Head: curs, GoalCol: r.GoalCol, HasGoal: r.HasGoal}
	}
	return VisualTo(l, r, target)
}

// VisualTo is Visual to a given row: for movement that skips rows, like
// folded ones or a page.
func VisualTo(l view.Layout, r text.Range, target view.Pos) text.Range {
	_, x := l.RowOf(r.Cursor(l.Buf))
	col := x
	if r.HasGoal {
		col = r.GoalCol
	}
	off := l.OffsetAt(target, col)
	return text.Range{Anchor: off, Head: off, GoalCol: col, HasGoal: true}
}

// runeBefore returns the rune ending at offset and its width in bytes.
// offset must be greater than 0.
func runeBefore(buf *text.Buffer, offset int) (rune, int) {
	prevBytes := buf.Slice(max(offset-utf8.UTFMax, 0), offset)
	return utf8.DecodeLastRune(prevBytes)
}

// LineEnd selects from the block cursor to the end of its line, before the
// '\n' (Helix's gl): A is LineEnd then a. Already there: an empty range.
func LineEnd(buf *text.Buffer, r text.Range) text.Range {
	c := r.Cursor(buf)
	line, _ := buf.LineOf(c)
	end := buf.Offset(line, len(buf.Line(line)))
	return text.Range{Anchor: c, Head: end}
}

// LineStart selects back from the block cursor to the start of its line
// (Helix's gh), the block's own rune left out: ghd cuts what's before it.
func LineStart(buf *text.Buffer, r text.Range) text.Range {
	c := r.Cursor(buf)
	line, _ := buf.LineOf(c)
	return text.Range{Anchor: c, Head: buf.Offset(line, 0)}
}

// FirstNonBlank selects back from the block cursor to the first rune of its
// line that isn't a space or a tab (Helix's gs). From inside the indent it
// just puts the cursor there; a blank line's target is its end.
func FirstNonBlank(buf *text.Buffer, r text.Range) text.Range {
	c := r.Cursor(buf)
	line, _ := buf.LineOf(c)
	start := buf.Offset(line, 0)
	end := start + len(buf.Line(line))
	target := end
	for off, ch := range buf.Runes(start) {
		if off >= end || (ch != ' ' && ch != '\t') {
			target = min(off, end)
			break
		}
	}
	if c <= target {
		return text.Range{Anchor: target, Head: target}
	}
	return text.Range{Anchor: c, Head: target}
}

// FileStart jumps to the start of the buffer (Helix's gg), selecting
// nothing: moving across the file navigates, it doesn't make an object.
func FileStart(buf *text.Buffer, r text.Range) text.Range {
	return text.Range{}
}

// LastLine jumps to the start of the last line (Helix's ge), selecting
// nothing; the empty line after a final '\n' doesn't count.
func LastLine(buf *text.Buffer, r text.Range) text.Range {
	last := buf.LineCount() - 1
	if last > 0 && len(buf.Line(last)) == 0 {
		last--
	}
	start := buf.Offset(last, 0)
	return text.Range{Anchor: start, Head: start}
}

// Lines is Helix's x: select the line the range is on, whole, '\n'
// included; on a range that already covers whole lines, grow it by count
// lines below. count lines from the first one otherwise.
func Lines(buf *text.Buffer, r text.Range, count int) text.Range {
	count = max(count, 1)
	from, to := r.From(), r.To()
	first, _ := buf.LineOf(from)
	start := buf.Offset(first, 0)
	atLineStart := func(off int) bool {
		l, lo := buf.LineOf(off)
		_ = l
		return lo == 0
	}
	whole := to > from && start == from && (atLineStart(to) || to == buf.Len())
	var next int // the first line to take
	if whole {
		next, _ = buf.LineOf(to)
		if to == buf.Len() && !atLineStart(to) {
			return r // already at the end of the file
		}
	} else {
		last, _ := buf.LineOf(max(to-1, from))
		next = last + 1
		count--
	}
	end := to
	if !whole {
		end = lineEndWithBreak(buf, next-1)
	}
	for i := 0; i < count && next < buf.LineCount(); i++ {
		end = lineEndWithBreak(buf, next)
		next++
	}
	if end <= from && !whole {
		end = from
	}
	return text.Range{Anchor: start, Head: end}
}

// lineEndWithBreak is the offset just after a line's '\n', or the end of
// the buffer for the last line.
func lineEndWithBreak(buf *text.Buffer, line int) int {
	if line+1 < buf.LineCount() {
		return buf.Offset(line+1, 0)
	}
	return buf.Len()
}
