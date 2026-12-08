package text

import (
	"bytes"
	"fmt"
	"math/rand"
	"testing"
)

// bigFile builds ~size bytes of Go-looking lines (about 33 bytes each).
func bigFile(size int) []byte {
	line := []byte("func f() { return x + y * 42 }\n")
	return bytes.Repeat(line, size/len(line))
}

var sizes = []int{1 << 20, 10 << 20, 100 << 20}

func sizeName(n int) string { return fmt.Sprintf("%dMB", n>>20) }

// bufWithEdits returns a buffer with n scattered inserts, so it has ~2n+1
// pieces: what a long editing session leaves behind.
func bufWithEdits(src []byte, n int) *Buffer {
	b := New(src)
	r := rand.New(rand.NewSource(1))
	for range n {
		b.Insert(r.Intn(b.Len()), []byte("x"))
	}
	return b
}

func BenchmarkNew(b *testing.B) {
	for _, size := range sizes {
		src := bigFile(size)
		b.Run(sizeName(size), func(b *testing.B) {
			for b.Loop() {
				New(src)
			}
		})
	}
}

func BenchmarkInsert(b *testing.B) {
	for _, size := range sizes {
		src := bigFile(size)
		for _, where := range []string{"start", "middle", "end"} {
			b.Run(sizeName(size)+"/"+where, func(b *testing.B) {
				buf := New(src)
				for b.Loop() {
					off := map[string]int{"start": 0, "middle": buf.Len() / 2, "end": buf.Len()}[where]
					buf.Insert(off, []byte("x"))
				}
			})
		}
	}
}

func BenchmarkDelete(b *testing.B) {
	for _, size := range sizes {
		src := bigFile(size)
		b.Run(sizeName(size)+"/start", func(b *testing.B) {
			buf := New(src)
			for b.Loop() {
				buf.Delete(0, 1)
			}
		})
	}
}

// Snapshot is taken before every edit for undo.
func BenchmarkSnapshot(b *testing.B) {
	for _, size := range sizes {
		src := bigFile(size)
		b.Run(sizeName(size), func(b *testing.B) {
			buf := New(src)
			for b.Loop() {
				buf.Snapshot()
			}
		})
	}
}

// Len and Line are called per rendered row.
func BenchmarkLenFragmented(b *testing.B) {
	for _, edits := range []int{0, 1000, 10000, 100000} {
		buf := bufWithEdits(bigFile(10<<20), edits)
		b.Run(fmt.Sprintf("%dedits", edits), func(b *testing.B) {
			for b.Loop() {
				buf.Len()
			}
		})
	}
}

func BenchmarkLineFragmented(b *testing.B) {
	for _, edits := range []int{0, 1000, 10000, 100000} {
		buf := bufWithEdits(bigFile(10<<20), edits)
		mid := buf.LineCount() / 2
		b.Run(fmt.Sprintf("%dedits", edits), func(b *testing.B) {
			for b.Loop() {
				buf.Line(mid)
			}
		})
	}
}

// One screenful: what render does per frame.
func BenchmarkScreenful(b *testing.B) {
	for _, size := range sizes {
		buf := New(bigFile(size))
		mid := buf.LineCount() / 2
		b.Run(sizeName(size), func(b *testing.B) {
			for b.Loop() {
				for n := mid; n < mid+50; n++ {
					buf.Line(n)
				}
			}
		})
	}
}

func BenchmarkLineOf(b *testing.B) {
	for _, size := range sizes {
		buf := New(bigFile(size))
		b.Run(sizeName(size), func(b *testing.B) {
			for b.Loop() {
				buf.LineOf(buf.Len() / 2)
			}
		})
	}
}

// Bytes copies the whole buffer; highlight, LSP and search call it per edit.
func BenchmarkBytes(b *testing.B) {
	for _, size := range sizes {
		buf := New(bigFile(size))
		b.Run(sizeName(size), func(b *testing.B) {
			for b.Loop() {
				buf.Bytes()
			}
		})
	}
}

// Restore is undo: it scans the text again for its line index.
func BenchmarkRestore(b *testing.B) {
	for _, size := range sizes {
		buf := New(bigFile(size))
		snap := buf.Snapshot()
		buf.Insert(10, []byte("x"))
		b.Run(sizeName(size), func(b *testing.B) {
			for b.Loop() {
				buf.Restore(snap)
			}
		})
	}
}
