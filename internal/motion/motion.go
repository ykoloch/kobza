package motion

import (
	"unicode/utf8"

	"github.com/ykoloch/kobza/internal/text"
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
