package textobject

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

func at(off int) text.Range { return text.Range{Anchor: off, Head: off} }

func rg(anchor, head int) text.Range { return text.Range{Anchor: anchor, Head: head} }

// mi( takes what is between the parens, ma( the parens too; the cursor can
// be anywhere inside, or on either paren.
func TestPair(t *testing.T) {
	const src = "f(a, b) + g"

	cases := []struct {
		name   string
		cursor int
		ch     rune
		around bool
		want   text.Range
	}{
		{"inside", 3, '(', false, rg(2, 6)},
		{"around", 3, '(', true, rg(1, 7)},
		{"the closer names the pair too", 3, ')', false, rg(2, 6)},
		{"cursor on the opener", 1, '(', false, rg(2, 6)},
		{"cursor on the closer", 6, '(', false, rg(2, 6)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := Pair(text.New([]byte(src)), at(c.cursor), c.ch, c.around, 1)
			require.True(t, ok)
			require.Equal(t, c.want, got)
		})
	}
}

// Nested pairs: the cursor's own pair, and a count goes outward.
func TestPairNested(t *testing.T) {
	buf := text.New([]byte("a(b(c)d)e"))

	got, ok := Pair(buf, at(4), '(', false, 1)
	require.True(t, ok)
	require.Equal(t, rg(4, 5), got, "the inner pair: c")

	got, ok = Pair(buf, at(4), '(', false, 2)
	require.True(t, ok)
	require.Equal(t, rg(2, 7), got, "count 2: the outer one")

	// the cursor on b is in the outer pair only; the inner is passed over
	got, _ = Pair(buf, at(2), '(', false, 1)
	require.Equal(t, rg(2, 7), got)
}

// Brackets of other kinds don't confuse the search.
func TestPairKinds(t *testing.T) {
	buf := text.New([]byte("{[a] (b)}"))
	got, ok := Pair(buf, at(2), '[', true, 1)
	require.True(t, ok)
	require.Equal(t, rg(1, 4), got)

	got, ok = Pair(buf, at(7), '{', false, 1)
	require.True(t, ok)
	require.Equal(t, rg(1, 8), got)
}

// Quotes pair with themselves: inside is between the nearest two.
func TestPairQuotes(t *testing.T) {
	buf := text.New([]byte(`say "hi there" now`))

	got, ok := Pair(buf, at(7), '"', false, 1)
	require.True(t, ok)
	require.Equal(t, rg(5, 13), got)

	got, _ = Pair(buf, at(7), '"', true, 1)
	require.Equal(t, rg(4, 14), got)
}

// On a quote it is the opener when an even number of quotes precede it on
// the line, else the closer.
func TestPairOnQuote(t *testing.T) {
	buf := text.New([]byte(`a "b" c "d"`))

	got, _ := Pair(buf, at(2), '"', false, 1)
	require.Equal(t, rg(3, 4), got, "on the opener")
	got, _ = Pair(buf, at(4), '"', false, 1)
	require.Equal(t, rg(3, 4), got, "on the closer")
	got, _ = Pair(buf, at(8), '"', false, 1)
	require.Equal(t, rg(9, 10), got, "the second pair's opener")
}

// No pair around the cursor: not found, and the range is left alone.
func TestPairNotFound(t *testing.T) {
	buf := text.New([]byte("a (b) c"))
	r := at(6)
	got, ok := Pair(buf, r, '(', false, 1)
	require.False(t, ok)
	require.Equal(t, r, got)

	_, ok = Pair(buf, at(2), '(', false, 3)
	require.False(t, ok, "count past the outermost")

	_, ok = Pair(buf, at(2), 'x', false, 1)
	require.False(t, ok, "not a pair char")
}

// A backward selection stays backward.
func TestPairKeepsDirection(t *testing.T) {
	buf := text.New([]byte("(ab)"))
	got, _ := Pair(buf, rg(3, 1), '(', false, 1)
	require.Equal(t, rg(3, 1), got)
}

// Multi-byte runes: offsets are bytes.
func TestPairCyrillic(t *testing.T) {
	buf := text.New([]byte("(привет)"))
	got, ok := Pair(buf, at(3), '(', false, 1)
	require.True(t, ok)
	require.Equal(t, rg(1, 13), got)
}

// m picks the closest bracket pair of any kind.
func TestClosest(t *testing.T) {
	buf := text.New([]byte("a[b(c)d]e"))

	got, ok := Closest(buf, at(4), false, 1)
	require.True(t, ok)
	require.Equal(t, rg(4, 5), got, "the parens around c")

	got, ok = Closest(buf, at(4), true, 2)
	require.True(t, ok)
	require.Equal(t, rg(1, 8), got, "count 2: the square brackets, around")

	got, _ = Closest(buf, at(2), false, 1)
	require.Equal(t, rg(2, 7), got, "from b: the square ones")

	_, ok = Closest(buf, at(0), false, 1)
	require.False(t, ok)
}

// w takes the word under the cursor, W the whole run without spaces;
// around adds the space after it, else the one before.
func TestWord(t *testing.T) {
	const src = "foo bar-baz qux"

	cases := []struct {
		name   string
		cursor int
		around bool
		long   bool
		want   text.Range
	}{
		{"inside a word", 5, false, false, rg(4, 7)},
		{"punctuation is its own word", 7, false, false, rg(7, 8)},
		{"WORD runs over punctuation", 5, false, true, rg(4, 11)},
		{"around takes the space after", 1, true, false, rg(0, 4)},
		{"around the last word takes the space before", 12, true, false, rg(11, 15)},
		{"on a space: nothing", 3, false, false, rg(3, 3)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Word(text.New([]byte(src)), at(c.cursor), c.around, c.long)
			require.Equal(t, c.want, got)
		})
	}
}
