package vcs

import (
	"bytes"
	"slices"
)

// Kind is how a line differs from the committed text.
type Kind int

const (
	Added Kind = iota + 1
	Modified
	Removed
)

// Hunk is one stretch of change: lines [Start, End) of the current text
// stand where lines [OldStart, OldEnd) of the base were. A pure removal
// has no lines left, so End == Start and the cut was just before line
// Start; a pure addition replaces nothing, OldEnd == OldStart.
type Hunk struct {
	Start, End       int
	OldStart, OldEnd int
	Kind             Kind
}

// maxEdits caps the work of one diff: past this many changed lines the
// whole stretch is reported as one modified hunk instead of exact ones.
const maxEdits = 1000

// Diff compares base with cur line by line and returns what changed, in
// order. Lines are cut at '\n' as the text buffer does, so line numbers
// are the buffer's.
func Diff(base, cur []byte) []Hunk {
	a, b := splitLines(base), splitLines(cur)

	// most edits touch the middle of a file: don't diff what is the same
	pre := 0
	for pre < len(a) && pre < len(b) && bytes.Equal(a[pre], b[pre]) {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && bytes.Equal(a[len(a)-1-suf], b[len(b)-1-suf]) {
		suf++
	}
	a, b = a[pre:len(a)-suf], b[pre:len(b)-suf]

	delA, insB := compare(a, b)
	var out []Hunk
	for i, j := 0, 0; i < len(a) || j < len(b); {
		if (i >= len(a) || !delA[i]) && (j >= len(b) || !insB[j]) {
			i, j = i+1, j+1 // a line both sides have
			continue
		}
		si, sj := i, j
		// removed and added lines with no shared line between: one change
		for more := true; more; {
			more = false
			for i < len(a) && delA[i] {
				i, more = i+1, true
			}
			for j < len(b) && insB[j] {
				j, more = j+1, true
			}
		}
		h := Hunk{Start: pre + sj, End: pre + j, OldStart: pre + si, OldEnd: pre + i, Kind: Modified}
		switch {
		case i == si:
			h.Kind = Added
		case j == sj:
			h.Kind = Removed
		}
		out = append(out, h)
	}
	return out
}

// Marks is the gutter's view of hunks: the kind of change on each line of
// a text of lines lines. A removal marks the line after the cut, or the
// last line when it was at the end.
func Marks(hunks []Hunk, lines int) map[int]Kind {
	if len(hunks) == 0 {
		return nil
	}
	out := map[int]Kind{}
	for _, h := range hunks {
		if h.Kind == Removed {
			if line := min(h.Start, lines-1); out[line] == 0 {
				out[line] = Removed
			}
			continue
		}
		for l := h.Start; l < h.End; l++ {
			out[l] = h.Kind
		}
	}
	return out
}

// splitLines cuts b at every '\n' without copying. The last piece, after
// the final '\n', stays even when empty: a text always has that line.
func splitLines(b []byte) [][]byte {
	return bytes.Split(b, []byte{'\n'})
}

// compare says which lines of a are gone and which lines of b are new,
// when the rest is the longest common run of lines (Myers' O(ND) diff).
func compare(a, b [][]byte) (delA, insB []bool) {
	delA, insB = make([]bool, len(a)), make([]bool, len(b))
	if len(a) == 0 || len(b) == 0 {
		fill(delA)
		fill(insB)
		return delA, insB
	}
	// equal lines get equal numbers, so the inner loop compares ints
	ids := map[string]int{}
	number := func(lines [][]byte) []int {
		out := make([]int, len(lines))
		for i, l := range lines {
			id, ok := ids[string(l)]
			if !ok {
				id = len(ids)
				ids[string(l)] = id
			}
			out[i] = id
		}
		return out
	}
	x, y := number(a), number(b)

	n, m := len(x), len(y)
	limit := min(n+m, maxEdits)
	off := limit + 1
	v := make([]int, 2*limit+3) // furthest x reached on each diagonal k, at v[off+k]
	// trace[d] holds v for k = -d..d after round d: the way back
	var trace [][]int
	for d := 0; d <= limit; d++ {
		for k := -d; k <= d; k += 2 {
			var px int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				px = v[off+k+1] // down: a line of b is new
			} else {
				px = v[off+k-1] + 1 // right: a line of a is gone
			}
			py := px - k
			for px < n && py < m && x[px] == y[py] {
				px, py = px+1, py+1
			}
			v[off+k] = px
			if px >= n && py >= m {
				trace = append(trace, slices.Clone(v[off-d:off+d+1]))
				walkBack(trace, n, m, delA, insB)
				return delA, insB
			}
		}
		trace = append(trace, slices.Clone(v[off-d:off+d+1]))
	}
	// too different to be exact
	fill(delA)
	fill(insB)
	return delA, insB
}

// walkBack follows trace from (n, m) to the start and marks each step that
// was not along a diagonal: a step down is a new line of b, a step right a
// gone line of a.
func walkBack(trace [][]int, n, m int, delA, insB []bool) {
	x, y := n, m
	for d := len(trace) - 1; d > 0; d-- {
		prev := trace[d-1] // v after round d-1, k = -(d-1)..d-1 at prev[k+d-1]
		at := func(k int) int { return prev[k+d-1] }
		k := x - y
		var pk int
		if k == -d || (k != d && at(k-1) < at(k+1)) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := at(pk)
		py := px - pk
		if pk == k+1 {
			insB[py] = true
		} else {
			delA[px] = true
		}
		x, y = px, py
	}
}

func fill(s []bool) {
	for i := range s {
		s[i] = true
	}
}
