package vcs

import (
	"bytes"
	"testing"
)

// BenchmarkDiffOneEdit is a keystroke in a file at the diff's size limit:
// a few MB, one changed line in the middle.
func BenchmarkDiffOneEdit(b *testing.B) {
	base := bytes.Repeat([]byte("func f() { return x + y * 42 }\n"), (4<<20)/32)
	cur := bytes.Clone(base)
	cur[len(cur)/2] = 'X'
	for b.Loop() {
		Marks(Diff(base, cur), 1<<17)
	}
}

// BenchmarkDiffRewrite is a bigger change: every 10th line differs.
func BenchmarkDiffRewrite(b *testing.B) {
	base := bytes.Repeat([]byte("func f() { return x + y * 42 }\n"), 20000)
	lines := bytes.Split(base, []byte{'\n'})
	for i := 0; i < len(lines); i += 10 {
		lines[i] = []byte("changed line")
	}
	cur := bytes.Join(lines, []byte{'\n'})
	for b.Loop() {
		Diff(base, cur)
	}
}
