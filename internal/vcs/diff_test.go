package vcs

import (
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// lines is a text of one line per word: "a b c" is "a\nb\nc".
func lines(words string) []byte {
	return []byte(strings.ReplaceAll(words, " ", "\n"))
}

func TestDiff(t *testing.T) {
	cases := []struct {
		name      string
		base, cur string
		want      []Hunk
	}{
		{"same", "a b c", "a b c", nil},
		{"line added in the middle", "a c", "a b c", []Hunk{{Start: 1, End: 2, OldStart: 1, OldEnd: 1, Kind: Added}}},
		{"line removed", "a b c", "a c", []Hunk{{Start: 1, End: 1, OldStart: 1, OldEnd: 2, Kind: Removed}}},
		{"line changed", "a b c", "a X c", []Hunk{{Start: 1, End: 2, OldStart: 1, OldEnd: 2, Kind: Modified}}},
		{"two lines for one", "a b c", "a X Y c", []Hunk{{Start: 1, End: 3, OldStart: 1, OldEnd: 2, Kind: Modified}}},
		{"added at the start", "b c", "a b c", []Hunk{{Start: 0, End: 1, OldStart: 0, OldEnd: 0, Kind: Added}}},
		{"two apart", "a b c d e", "a X c d E", []Hunk{
			{Start: 1, End: 2, OldStart: 1, OldEnd: 2, Kind: Modified},
			{Start: 4, End: 5, OldStart: 4, OldEnd: 5, Kind: Modified},
		}},
		{"all new", "", "a b", []Hunk{{Start: 0, End: 2, OldStart: 0, OldEnd: 1, Kind: Modified}}},
	}
	for _, c := range cases {
		require.Equal(t, c.want, Diff(lines(c.base), lines(c.cur)), c.name)
	}
}

// A trailing newline is a line of its own, empty: adding one at the end of a
// file with none is a change on the last line.
func TestDiffTrailingNewline(t *testing.T) {
	h := Diff([]byte("a\nb"), []byte("a\nb\n"))
	require.Equal(t, []Hunk{{Start: 2, End: 3, OldStart: 2, OldEnd: 2, Kind: Added}}, h)
	require.Empty(t, Diff([]byte("a\nb\n"), []byte("a\nb\n")))
}

func TestMarks(t *testing.T) {
	hunks := Diff(lines("a b c d e f"), lines("a X c Y1 Y2 e"))
	// b -> X modified; d f -> Y1 Y2 e? the exact split is the diff's: check
	// the marks cover exactly the hunks' lines
	got := Marks(hunks, 6)
	for _, h := range hunks {
		for l := h.Start; l < h.End; l++ {
			require.Equal(t, h.Kind, got[l])
		}
	}

	// a removal marks the line after the cut; at the end, the last line
	require.Equal(t, map[int]Kind{1: Removed}, Marks(Diff(lines("a b c"), lines("a c")), 2))
	require.Equal(t, map[int]Kind{1: Removed}, Marks(Diff(lines("a b c"), lines("a b")), 2))
	require.Nil(t, Marks(nil, 5))
}

// lcsLen is the oracle: the textbook table for the longest common
// subsequence of lines.
func lcsLen(a, b [][]byte) int {
	t := make([][]int, len(a)+1)
	for i := range t {
		t[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if string(a[i]) == string(b[j]) {
				t[i][j] = t[i+1][j+1] + 1
			} else {
				t[i][j] = max(t[i+1][j], t[i][j+1])
			}
		}
	}
	return t[0][0]
}

// On random texts the hunks must rebuild cur from base, be in order and
// apart, and remove no more than the textbook minimum.
func TestDiffAgainstOracle(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	words := []string{"a", "b", "c", "d", "e", "f", "g", ""}
	random := func(n int) []byte {
		out := make([]string, n)
		for i := range out {
			out[i] = words[r.Intn(len(words))]
		}
		return []byte(strings.Join(out, "\n"))
	}
	for range 500 {
		base, cur := random(r.Intn(30)), random(r.Intn(30))
		hunks := Diff(base, cur)

		a, b := splitLines(base), splitLines(cur)
		var rebuilt [][]byte
		oldAt, newAt, gone := 0, 0, 0
		for _, h := range hunks {
			require.GreaterOrEqual(t, h.OldStart, oldAt, "hunks in order")
			require.GreaterOrEqual(t, h.Start, newAt)
			rebuilt = append(rebuilt, a[oldAt:h.OldStart]...) // untouched lines between
			require.Equal(t, a[oldAt:h.OldStart], b[newAt:h.Start], "what lies between hunks is the same")
			rebuilt = append(rebuilt, b[h.Start:h.End]...)
			oldAt, newAt = h.OldEnd, h.End
			gone += h.OldEnd - h.OldStart
			require.True(t, h.End > h.Start || h.OldEnd > h.OldStart, "a hunk changes something")
		}
		rebuilt = append(rebuilt, a[oldAt:]...)
		require.Equal(t, string(cur), string(slices.Concat(joinLines(rebuilt)...)), "base + hunks = cur")
		require.Equal(t, len(a)-lcsLen(a, b), gone, "no more lines removed than needed")
	}
}

func joinLines(ls [][]byte) [][]byte {
	out := make([][]byte, 0, len(ls)*2)
	for i, l := range ls {
		if i > 0 {
			out = append(out, []byte{'\n'})
		}
		out = append(out, l)
	}
	return out
}

// Texts too different for an exact diff still give a sound answer: one
// modified stretch.
func TestDiffGivesUpOnWildlyDifferentTexts(t *testing.T) {
	var a, b []string
	for i := range 3000 {
		a = append(a, "old"+string(rune('A'+i%26))+strings.Repeat("x", i))
		b = append(b, "new"+string(rune('A'+i%26))+strings.Repeat("y", i))
	}
	h := Diff([]byte(strings.Join(a, "\n")), []byte(strings.Join(b, "\n")))
	require.Equal(t, []Hunk{{Start: 0, End: 3000, OldStart: 0, OldEnd: 3000, Kind: Modified}}, h)
}
