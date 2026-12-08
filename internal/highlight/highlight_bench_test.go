package highlight

import (
	"bytes"
	"fmt"
	"testing"
)

// goFile is valid Go of about size bytes.
func goFile(size int) []byte {
	fn := []byte("func f(x, y int) int {\n\tif x > y {\n\t\treturn x + y*42 // sum\n\t}\n\treturn \"s\"[0]\n}\n\n")
	return append([]byte("package p\n\n"), bytes.Repeat(fn, size/len(fn))...)
}

var benchSizes = []int{1 << 20, 10 << 20, 32 << 20}

// BenchmarkFirstParse is what opening a big file costs.
func BenchmarkFirstParse(b *testing.B) {
	h, ok := New("go")
	if !ok {
		b.Skip("no go grammar")
	}
	for _, size := range benchSizes {
		b.Run(fmt.Sprintf("%dMB", size>>20), func(b *testing.B) {
			src := goFile(size)
			for b.Loop() {
				s := h.Session()
				s.Parse(src)
				s.Close()
			}
		})
	}
}

// BenchmarkKeystroke is what the editor pays per edit in the middle of a
// big file: reparse, then name the screen that is drawn.
func BenchmarkKeystroke(b *testing.B) {
	h, ok := New("go")
	if !ok {
		b.Skip("no go grammar")
	}
	for _, size := range benchSizes {
		b.Run(fmt.Sprintf("%dMB", size>>20), func(b *testing.B) {
			src := goFile(size)
			s := h.Session()
			defer s.Close()
			s.Parse(src)
			mid := len(src) / 2
			for b.Loop() {
				next := append(append(append([]byte(nil), src[:mid]...), 'x'), src[mid:]...)
				s.Parse(next)
				sp := s.Spans()
				for off := mid - 2000; off < mid+2000; off++ {
					sp.Scope(off)
				}
				src = next
			}
		})
	}
}
