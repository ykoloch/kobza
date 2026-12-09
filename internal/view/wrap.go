package view

import (
	"unicode"
	"unicode/utf8"
)

// minWrapWidth is the narrowest text area lines are wrapped in, as in
// Helix: in less room the wrapped rows are all indicator.
const minWrapWidth = 11

// Wrap says how a line too long for the text area is broken into rows.
// The zero value breaks nothing.
type Wrap struct {
	On bool
	// a word of at most this many columns that doesn't fit moves whole to
	// the next row; a longer one is cut at the edge
	MaxWrap int
	// the indent a wrapped row keeps, at most
	MaxIndent int
	// drawn after the kept indent on each wrapped row
	Indicator string
	// columns of the text area, set for each window
	Width int
}

// Active reports whether lines are wrapped at all.
func (w Wrap) Active() bool { return w.On && w.Width >= minWrapWidth }

// Seg is a row of a line: bytes Start..End of it, drawn from column X. A
// wrapped row (not the first) has Indent columns of blank, then the
// indicator, which fills Indent..X.
type Seg struct {
	Start, End int
	Indent, X  int
}

// Segments breaks line into the rows it is drawn in, always at least one.
// A row's last column is never text the cursor can't reach: the cell after
// the line's last rune, where the cursor sits at the line's end, is a place
// like any, and moves to a row of its own when the line fills the last one.
func (w Wrap) Segments(line []byte) []Seg {
	if !w.Active() || Width(line) < w.Width {
		return []Seg{{End: len(line)}}
	}
	// the limits are a part of the width, as in Helix, so a small window
	// can still hold a word and the indent
	maxWrap := max(min(w.MaxWrap, w.Width/4), 0)
	indent := indentWidth(line)
	if indent > min(w.MaxIndent, w.Width*2/5) {
		indent = 0
	}
	mark := utf8.RuneCountInString(w.Indicator)
	if indent+mark > w.Width/2 {
		mark = 0
	}
	contX := indent + mark

	segs := []Seg{{}}
	x := 0                 // the column the next rune goes to
	wordOff, wordX := 0, 0 // the word being laid out: where it starts, in the line and on the row
	rowX := 0              // the column the row's text starts at
	newRow := func(off int) {
		segs[len(segs)-1].End = off
		segs = append(segs, Seg{Start: off, Indent: indent, X: contX})
		rowX = contX
	}

	// off == len(line) is the cell after the last rune: it needs room too
	for off := 0; ; {
		r, size := '\n', 0
		if off < len(line) {
			r, size = utf8.DecodeRune(line[off:])
		}
		// no room on the row: cut here, or take the word down to the next one
		for x >= w.Width {
			if x-wordX > maxWrap || wordX == rowX {
				newRow(off)
				x, wordOff, wordX = contX, off, contX
				continue
			}
			newRow(wordOff)
			x = contX
			for _, wr := range string(line[wordOff:off]) {
				x = RuneEnd(wr, x)
			}
			wordX = contX
		}
		x = RuneEnd(r, x)
		if !isWordRune(r) {
			wordOff, wordX = off+size, x
		}
		if off >= len(line) {
			break
		}
		off += size
	}
	segs[len(segs)-1].End = len(line)
	return segs
}

// isWordRune says whether r is inside a word: a row may end after any
// rune that isn't.
func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// indentWidth is the columns of blank a line starts with; all of it for a
// line of blanks.
func indentWidth(line []byte) int {
	x := 0
	for _, r := range string(line) {
		if r != ' ' && r != '\t' {
			break
		}
		x = RuneEnd(r, x)
	}
	return x
}
