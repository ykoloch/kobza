package view

import (
	"iter"

	"github.com/ykoloch/kobza/internal/text"
)

// Row is a line of text on the screen.
type Row struct {
	Line    int    // the buffer line
	Start   int    // offset of its first byte
	Content []byte // without the '\n'
	// Folded is how many lines are hidden below this one in a fold
	Folded int
}

// Rows yields the lines of buf from top down, the folded ones left out:
// the one layout the screen, the scroll and the cursor all read.
func Rows(buf *text.Buffer, f *Folds, top int) iter.Seq[Row] {
	return func(yield func(Row) bool) {
		for line := top; line < buf.LineCount(); {
			row := Row{Line: line, Start: buf.Offset(line, 0), Content: buf.Line(line)}
			next := f.Next(line)
			if next > line+1 {
				row.Folded = next - line - 1
			}
			if !yield(row) {
				return
			}
			line = next
		}
	}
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
func Cells(content []byte) iter.Seq[Cell] {
	return func(yield func(Cell) bool) {
		x := 0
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

// ScrollFolded is Scroll for lines with folds: the margins count lines on
// the screen, not hidden ones.
func ScrollFolded(top, height, line int, f *Folds) int {
	return f.LineAt(Scroll(f.Visible(top), height, f.Visible(line)))
}
