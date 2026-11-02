package view

const TabWidth = 4 // todo: config

// Column returns the screen's cell
// number of a rune of line in a given column
func Column(line []byte, byteCol int) int {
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
