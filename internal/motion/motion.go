package motion

import (
	"unicode/utf8"

	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/view"
)

// Right moves the cursor one rune forward, across line ends,
// and collapses the range.
func Right(buf *text.Buffer, r text.Range) text.Range {
	curs := r.Cursor()
	bufLen := buf.Len()
	if curs >= bufLen {
		return text.Range{Anchor: bufLen, Head: bufLen}
	}

	nextBytes := buf.Bytes()[curs:]
	_, width := utf8.DecodeRune(nextBytes)

	return text.Range{Anchor: curs + width, Head: curs + width}
}

// Left moves the cursor one rune backward, across line ends,
// and collapses the range.
func Left(buf *text.Buffer, r text.Range) text.Range {
	curs := r.Cursor()
	if curs <= 0 {
		return text.Range{Anchor: 0, Head: 0}
	}

	prevBytes := buf.Bytes()[:curs]
	_, width := utf8.DecodeLastRune(prevBytes)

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

// vertical moves the cursor delta lines (negative is up) to the same
// screen column, clamped to the target line's end, and collapses the
// range. If the target line is outside the buffer, it stays put.
func vertical(buf *text.Buffer, r text.Range, delta int) text.Range {
	lineNum, lineOff := buf.LineOf(r.Cursor())
	target := lineNum + delta
	if target < 0 || target >= buf.LineCount() {
		return text.Range{Anchor: r.Cursor(), Head: r.Cursor()}
	}

	lineContent := buf.Line(lineNum)
	col := view.Column(lineContent, lineOff)

	targetLineContent := buf.Line(target)
	targetLineOff := view.LineOffset(targetLineContent, col)
	offset := buf.Offset(target, targetLineOff)
	return text.Range{Anchor: offset, Head: offset}
}
