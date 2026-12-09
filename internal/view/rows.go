package view

import "iter"

// Row is a row of text on the screen: a line, or a part of a wrapped one.
type Row struct {
	Line    int    // the buffer line
	Start   int    // offset of its first byte
	Content []byte // without the '\n'
	// Seg is the row's place in its line, 0 for the first (and, unwrapped,
	// the only) one; Last is the line's last row, the one the cell after
	// the text and the fold's mark go on
	Seg  int
	Last bool
	// where the text starts on the row: wrapped ones keep an Indent of
	// blank and an indicator before it, up to column X
	Indent, X int
	// Folded is how many lines are hidden below this one in a fold
	Folded int
}

// Cell is a rune of a line and where it is drawn: columns X up to End,
// more than one for a tab.
type Cell struct {
	Off  int // byte offset in the line
	Rune rune
	X    int
	End  int
}

// Cells yields the runes of a line with their columns.
func Cells(content []byte) iter.Seq[Cell] { return CellsFrom(content, 0) }

// CellsFrom is Cells for a row whose text starts at column x0.
func CellsFrom(content []byte, x0 int) iter.Seq[Cell] {
	return func(yield func(Cell) bool) {
		x := x0
		for off, r := range string(content) {
			end := RuneEnd(r, x)
			if !yield(Cell{off, r, x, end}) {
				return
			}
			x = end
		}
	}
}

// Width is the columns a line takes.
func Width(content []byte) int {
	x := 0
	for _, r := range string(content) {
		x = RuneEnd(r, x)
	}
	return x
}
