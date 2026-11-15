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
	lineNum, lineOff := buf.LineOf(r.Cursor())
	if lineNum == buf.LineCount()-1 {
		return text.Range{Head: r.Cursor(), Anchor: r.Cursor()}
	}
	lineContent := buf.Line(lineNum)
	col := view.Column(lineContent, lineOff)

	nextLineContent := buf.Line(lineNum + 1)
	nextLineOff := view.LineOffset(nextLineContent, col)
	offset := buf.Offset(lineNum+1, nextLineOff)
	return text.Range{Anchor: offset, Head: offset}
}
