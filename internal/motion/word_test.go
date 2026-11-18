package motion

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// classOf sorts runes for word motions: '\n' is its own class (a wall
// between lines), other whitespace is space, letters, digits and '_' are word.
func TestClassOf(t *testing.T) {
	cases := []struct {
		r    rune
		want class
	}{
		{'\n', eol},
		{' ', space},
		{'\t', space},
		{'\r', space},
		{'a', word},
		{'Z', word},
		{'7', word},
		{'_', word}, // my_var is one word
		{'п', word}, // cyrillic is letters, not punctuation
		{'.', punct},
		{'-', punct},
		{'(', punct},
		{':', punct},
		{'"', punct},
		{'😀', punct}, // not a letter: Helix's Unknown, folded into punct
	}

	for _, c := range cases {
		t.Run(strconv.QuoteRune(c.r), func(t *testing.T) {
			require.Equal(t, c.want, classOf(c.r))
		})
	}
}

// A word starts at next when the class changes and next isn't space:
// spaces never start an object, they trail the one before them.
func TestIsWordStart(t *testing.T) {
	cases := []struct {
		name       string
		prev, next rune
		want       bool
	}{
		{"same word goes on", 'o', 'o', false},
		{"word then space", 'o', ' ', false},
		{"space then word", ' ', 'b', true},
		{"word then punct", 'o', '.', true},
		{"punct then word", '.', 'b', true},
		{"same punct goes on", ':', '=', false},
		{"word then newline", 'o', '\n', true},
		{"newline then word", '\n', 'b', true},
		{"space then newline", ' ', '\n', true},
		{"newline then space", '\n', ' ', false},
		{"tab then space", '\t', ' ', false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, isWordStart(c.prev, c.next))
		})
	}
}

// NextWordStart (w) selects from the cursor up to the next word start:
// Head is that start (exclusive), so the block lands just before the word.
// Cases are ported from Helix's movement.rs, converted to byte offsets.
func TestNextWordStart(t *testing.T) {
	sel := func(anchor, head int) text.Range { return text.Range{Anchor: anchor, Head: head} }

	cases := []struct {
		name    string
		content string
		r       text.Range
		want    text.Range
	}{
		{"empty buffer stays", "", sel(0, 0), sel(0, 0)},
		{"at Len stays", "foo", sel(3, 3), sel(3, 3)},
		// the word plus its trailing space: the block lands on the space
		{"stops at the first space", "foo bar", sel(0, 0), sel(0, 4)},
		{"last word runs to Len", "foo bar", sel(4, 4), sel(4, 7)},
		{"from mid-word", "foo bar", sel(1, 1), sel(1, 4)},
		{"long space gap is bridged", "foo    bar", sel(0, 0), sel(0, 7)},
		{"from spaces to the next word", "    foo", sel(0, 0), sel(0, 4)},
		// on a lone boundary the anchor moves to the next object
		{"from a space before a word", " foo bar", sel(0, 0), sel(1, 5)},
		{"from a lone punct", "foo.bar", sel(3, 3), sel(4, 7)},
		{"word stops at punct", "foo.bar", sel(0, 0), sel(0, 3)},
		{"punct run is one object", ":= x", sel(0, 0), sel(0, 3)},
		{"underscores join a word", "my_var x", sel(0, 0), sel(0, 7)},
		// a forward selection starts from Cursor() = Head-1, not from Head
		{"from a forward selection", "oh oh oh", sel(0, 2), sel(1, 3)},
		{"backward selection: anchor is irrelevant", "foo bar baz", sel(9, 0), sel(0, 4)},
		// '\n' is a wall: the word stops before it...
		{"stops at the line end", "foo\nbar", sel(0, 0), sel(0, 3)},
		// ...and the next w jumps over it to the next line
		{"from the line end", "foo\nbar", sel(0, 3), sel(4, 7)},
		{"from the newline itself", "foo\nbar", sel(3, 3), sel(4, 7)},
		{"empty lines are bridged", "foo\n\n\nbar", sel(0, 3), sel(6, 9)},
		// the next line's indentation is its own object, before the code
		{"onto an indented line selects the indent", "foo\n    bar", sel(0, 3), sel(4, 8)},
		{"only newlines", "\n\n\n", sel(0, 0), sel(3, 3)},
		// "привет" is 12 bytes: one word, then the space
		{"cyrillic is one word", "привет мир", sel(0, 0), sel(0, 13)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := text.New([]byte(c.content))
			require.Equal(t, c.want, NextWordStart(buf, c.r))
		})
	}
}
