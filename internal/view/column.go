package view

// TabWidth is the distance between tab stops, in cells.
const TabWidth = 4 // todo: config

// CellCol returns the cell column at which the byte at byteCol
// of line is drawn: cells counted from the start of the text.
func CellCol(line []byte, byteCol int) int {
	x := 0
	for i, r := range string(line) {
		if i == byteCol {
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
