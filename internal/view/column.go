package view

// TabWidth is the distance between tab stops, in cells.
const TabWidth = 4 // todo: config

// Column returns the column, in cells from the start of the text,
// at which the byte at line offset lineOff of line is drawn.
func Column(line []byte, lineOff int) int {
	x := 0
	for i, r := range string(line) {
		if i == lineOff {
			return x
		}
		x = RuneEnd(r, x)
	}
	return x
}

// LineOffset returns the line offset of the rune drawn at column col.
// A column inside a tab maps to the tab, a column past the end of
// line maps to len(line). Column is the inverse.
func LineOffset(line []byte, col int) int {
	x := 0
	for i, r := range string(line) {
		end := RuneEnd(r, x)
		if col < end {
			return i
		}
		x = end
	}
	return len(line)
}

// RuneEnd returns the column just past rune r
// starting at column x.
func RuneEnd(r rune, x int) int {
	if r == '\t' {
		return (x/TabWidth + 1) * TabWidth
	}
	return x + 1
}
