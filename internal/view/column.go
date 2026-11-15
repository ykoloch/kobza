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
		if r == '\t' {
			x = (x/TabWidth + 1) * TabWidth
		} else {
			x++
		}
	}
	return x
}
