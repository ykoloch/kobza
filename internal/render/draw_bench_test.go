package render

import (
	"bytes"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
)

// BenchmarkDrawBigFile is one frame in the middle of a 100 MB file: it must
// cost the screen, not the file.
func BenchmarkDrawBigFile(b *testing.B) {
	scr := tcell.NewSimulationScreen("UTF-8")
	if err := scr.Init(); err != nil {
		b.Fatal(err)
	}
	defer scr.Fini()
	scr.SetSize(120, 40)
	buf := text.New(bytes.Repeat([]byte("func f() { return x + y * 42 }\n"), (100<<20)/32))
	top := buf.LineCount() / 2
	off := buf.Offset(top+5, 3)
	sel := text.Single(text.Range{Anchor: off, Head: off + 1})
	for b.Loop() {
		Draw(scr, buf, top, sel, mode.Normal, mustLoad("ao"), Status{})
	}
}
