package selection

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

func rg(anchor, head int) text.Range { return text.Range{Anchor: anchor, Head: head} }

func sel(rs ...text.Range) text.Selection { return text.NewSelection(rs, 0) }

func must(t *testing.T, pattern string) func(*text.Buffer, text.Selection) text.Selection {
	t.Helper()
	re, err := Compile(pattern)
	require.NoError(t, err)
	return func(buf *text.Buffer, s text.Selection) text.Selection {
		got, ok := SelectMatches(buf, s, re)
		require.True(t, ok)
		return got
	}
}

// C: a cursor is copied to the same column of the line below; the copy
// becomes the primary one, like Helix.
func TestCopyOnLineForward(t *testing.T) {
	buf := text.New([]byte("abcd\nefgh\nijkl"))

	got := CopyOnLine(buf, text.Single(rg(2, 2)), true, 1)

	require.Equal(t, []text.Range{rg(2, 2), rg(7, 7)}, got.Ranges())
	require.Equal(t, rg(7, 7), got.Primary())
}

// A count copies that many lines down; each copy aims at the same column.
func TestCopyOnLineCount(t *testing.T) {
	buf := text.New([]byte("abcd\nefgh\nijkl"))

	got := CopyOnLine(buf, text.Single(rg(1, 1)), true, 2)

	require.Equal(t, []text.Range{rg(1, 1), rg(6, 6), rg(11, 11)}, got.Ranges())
}

// Up and down stop at the buffer's ends: no copy past the last line.
func TestCopyOnLineStopsAtEnds(t *testing.T) {
	buf := text.New([]byte("ab\ncd"))

	require.Equal(t, 2, CopyOnLine(buf, text.Single(rg(0, 0)), true, 5).Len())
	require.Equal(t, 1, CopyOnLine(buf, text.Single(rg(0, 0)), false, 1).Len())
}

// Going up: the copy lands on the line above, same column.
func TestCopyOnLineBackward(t *testing.T) {
	buf := text.New([]byte("abcd\nefgh"))

	got := CopyOnLine(buf, text.Single(rg(7, 7)), false, 1)

	require.Equal(t, []text.Range{rg(2, 2), rg(7, 7)}, got.Ranges())
	require.Equal(t, rg(2, 2), got.Primary())
}

// A line too short for the column is skipped and doesn't use up the count.
func TestCopyOnLineSkipsShortLines(t *testing.T) {
	buf := text.New([]byte("abcd\nx\nefgh"))

	got := CopyOnLine(buf, text.Single(rg(3, 3)), true, 1)

	// the copy skips "x" and lands on 'h' of the third line
	require.Equal(t, []text.Range{rg(3, 3), rg(10, 10)}, got.Ranges())
}

// A selection is copied with its shape: columns 1-2 of the next line.
func TestCopyOnLineSelection(t *testing.T) {
	buf := text.New([]byte("abcd\nefgh"))

	got := CopyOnLine(buf, text.Single(rg(1, 3)), true, 1)

	require.Equal(t, []text.Range{rg(1, 3), rg(6, 8)}, got.Ranges())
}

func TestSelectAll(t *testing.T) {
	require.Equal(t, text.Single(rg(0, 5)), SelectAll(text.New([]byte("ab\ncd"))))
}

// s: the matches inside the ranges become the selection.
func TestSelectMatches(t *testing.T) {
	buf := text.New([]byte("a1 b22 c"))
	got := must(t, `\d+`)(buf, text.Single(rg(0, 8)))
	require.Equal(t, []text.Range{rg(1, 2), rg(4, 6)}, got.Ranges())
}

// Only inside the range: a match outside it doesn't count.
func TestSelectMatchesInsideRange(t *testing.T) {
	buf := text.New([]byte("a1 b22 c3"))
	got := must(t, `\d`)(buf, text.Single(rg(3, 6)))
	require.Equal(t, []text.Range{rg(4, 5), rg(5, 6)}, got.Ranges())
}

// No match: false, and the selection stays as it was.
func TestSelectMatchesNothing(t *testing.T) {
	buf := text.New([]byte("abc"))
	re, _ := Compile("z")
	got, ok := SelectMatches(buf, text.Single(rg(0, 3)), re)
	require.False(t, ok)
	require.Equal(t, text.Single(rg(0, 3)), got)
}

// ^ matches at every line start, so s ^ puts a cursor on each line.
func TestSelectMatchesLineStarts(t *testing.T) {
	buf := text.New([]byte("ab\ncd\nef"))
	got := must(t, `^`)(buf, text.Single(rg(0, 8)))
	require.Equal(t, []text.Range{rg(0, 0), rg(3, 3), rg(6, 6)}, got.Ranges())
}

// S: the text between matches becomes the ranges; the matches go.
func TestSplitMatches(t *testing.T) {
	buf := text.New([]byte("a, b,c"))
	re, _ := Compile(`,\s*`)
	got := SplitMatches(buf, text.Single(rg(0, 6)), re)
	require.Equal(t, []text.Range{rg(0, 1), rg(3, 4), rg(5, 6)}, got.Ranges())
}

// Alt-s: a range per line, the '\n' left out.
func TestSplitNewline(t *testing.T) {
	buf := text.New([]byte("ab\ncd\ne"))
	got := SplitNewline(buf, text.Single(rg(0, 7)))
	require.Equal(t, []text.Range{rg(0, 2), rg(3, 5), rg(6, 7)}, got.Ranges())
}

// K keeps the ranges that match, Alt-K those that don't.
func TestKeepMatches(t *testing.T) {
	buf := text.New([]byte("foo bar baz"))
	s := sel(rg(0, 3), rg(4, 7), rg(8, 11))
	re, _ := Compile("^ba")

	kept, ok := KeepMatches(buf, s, re, false)
	require.True(t, ok)
	require.Equal(t, []text.Range{rg(4, 7), rg(8, 11)}, kept.Ranges())

	left, ok := KeepMatches(buf, s, re, true)
	require.True(t, ok)
	require.Equal(t, []text.Range{rg(0, 3)}, left.Ranges())

	_, ok = KeepMatches(buf, s, regexpMust("zzz"), false)
	require.False(t, ok)
}

func regexpMust(p string) *regexp.Regexp { return regexp.MustCompile(p) }
