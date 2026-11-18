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

// last is the rune just passed, beyond the next one in the scan direction:
// true means last is a word's edge (b stops on it, e selects up to it).
func TestIsWordEdge(t *testing.T) {
	cases := []struct {
		name         string
		last, beyond rune
		want         bool
	}{
		{"word after space", 'b', ' ', true},
		{"space trails the word", ' ', 'o', false},
		{"punct after word", '.', 'o', true},
		{"same word goes on", 'o', 'o', false},
		{"word at line start", 'o', '\n', true},
		{"indent at line start", ' ', '\n', true},
		{"line end is not a word", '\n', 'o', false},
		{"blank lines go on", '\n', '\n', false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, isWordEdge(c.last, c.beyond))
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
		// a forward selection starts from Cursor(): the last selected rune, not Head
		{"from a forward selection", "oh oh oh", sel(0, 2), sel(1, 3)},
		{"backward selection: anchor is irrelevant", "foo bar baz", sel(9, 0), sel(0, 4)},
		// cursor on "т" (10), not its tail byte 11: next comes the lone "."
		{"from a forward selection ending in cyrillic", "привет.мир", sel(0, 12), sel(12, 13)},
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

// Ported from Helix movement.rs test_behaviour_when_moving_to_start_of_previous_words
// (count 1 only), in byte offsets. b returns a backward range: Head on the
// word start, Anchor just past where the cursor was.
func TestPrevWordStart(t *testing.T) {
	sel := func(anchor, head int) text.Range { return text.Range{Anchor: anchor, Head: head} }
	cases := []struct {
		name    string
		content string
		from    text.Range
		want    text.Range
	}{
		{"empty buffer stays", "", sel(0, 0), sel(0, 0)},
		{"at 0 stays", "foo", sel(0, 0), sel(0, 0)},
		{"from mid-word", "Basic backward", sel(3, 3), sel(4, 0)},
		{"word after spaces", "    Jump to", sel(5, 5), sel(6, 4)},
		// on a word start: the object is the spaces + word before
		{"from a word start to line start", "    Jump", sel(4, 4), sel(4, 0)},
		{"previous anchor is irrelevant", "Previous anchor", sel(12, 5), sel(6, 0)},
		{"from spaces to the first space", "    Starting", sel(0, 4), sel(4, 0)},
		{"underscores join a word", "Identifiers_with_underscores are", sel(0, 20), sel(20, 0)},
		{"through a newline selects the indent", "Jumping\n    \nback", sel(0, 13), sel(12, 8)},
		{"from the word end selects the word", "Jumping to", sel(6, 7), sel(7, 0)},
		{"punct is its own word", "alphanumeric.!,and.?=punctuation", sel(29, 30), sel(30, 21)},
		{"punct block before a word", "alphanumeric.!,and.?=punctuation", sel(30, 21), sel(21, 18)},
		{"word before a punct block", "alphanumeric.!,and.?=punctuation", sel(21, 18), sel(18, 15)},
		{"punct and spaces", "...   ... punctuation", sel(0, 10), sel(10, 6)},
		{"punct block back to start", "...   ... punctuation", sel(10, 6), sel(6, 0)},
		{"'_' doesn't join punct", ".._.._ punctuation", sel(0, 6), sel(5, 3)},
		{"newlines are bridged", "Newlines\n\nare", sel(0, 10), sel(8, 0)},
		{"from within a newline group", "Jumping    \n\n\n\n\nback", sel(0, 13), sel(11, 0)},
		{"all newlines", "\n\n\n\n\n", sel(5, 5), sel(0, 0)},
		{"space block after a newline", "   \n   \nJumping", sel(0, 8), sel(7, 4)},
		{"space block at the start", "   \n   \nJumping", sel(7, 4), sel(3, 0)},
		// from Len: no rune under the cursor, the object starts right there
		{"from Len", "foo bar", sel(7, 7), sel(7, 4)},
		// "привет " is 13 bytes, "р" of "мир" starts at 17
		{"cyrillic", "привет мир", sel(17, 17), sel(19, 13)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, PrevWordStart(text.New([]byte(c.content)), c.from))
		})
	}
}

// Ported from Helix movement.rs test_behaviour_when_moving_to_end_of_next_words
// (count 1 only), in byte offsets. e returns a forward range: the block
// (Head-1) sits on the word's last rune.
func TestNextWordEnd(t *testing.T) {
	sel := func(anchor, head int) text.Range { return text.Range{Anchor: anchor, Head: head} }
	cases := []struct {
		name    string
		content string
		from    text.Range
		want    text.Range
	}{
		{"empty buffer stays", "", sel(0, 0), sel(0, 0)},
		{"at Len stays", "foo", sel(3, 3), sel(3, 3)},
		{"from a word start to its end", "Basic forward", sel(0, 0), sel(0, 5)},
		// on the word's last rune: the next object is " motion"
		{"from a word end to the next end", "Basic forward motion", sel(0, 5), sel(5, 13)},
		{"from mid-word", "Basic forward", sel(2, 2), sel(2, 5)},
		// spaces lead the word: they join the object
		{"spaces before a word", "    Jumping to", sel(0, 0), sel(0, 11)},
		{"previous anchor is irrelevant", "Previous anchor is", sel(12, 2), sel(2, 8)},
		{"underscores join a word", "Identifiers_with_underscores are", sel(0, 0), sel(0, 28)},
		{"through a newline into indent", "Jumping\n    into starting", sel(0, 7), sel(8, 16)},
		{"word up to punct", "alphanumeric.!,and.?=punctuation", sel(0, 0), sel(0, 12)},
		{"punct block", "alphanumeric.!,and.?=punctuation", sel(0, 12), sel(12, 15)},
		{"word after punct", "alphanumeric.!,and.?=punctuation", sel(12, 15), sel(15, 18)},
		{"punct alone", "...   ... punctuation", sel(0, 0), sel(0, 3)},
		{"spaces then punct", "...   ... punctuation", sel(0, 3), sel(3, 9)},
		{"'_' doesn't join punct", ".._.._ punctuation", sel(0, 0), sel(0, 2)},
		{"word before newlines", "Newlines\n\nare bridged", sel(0, 0), sel(0, 8)},
		{"newlines are bridged", "Newlines\n\nare bridged", sel(0, 8), sel(10, 13)},
		{"from newlines through indent", "Jumping\n\n\n\n\n\n   from newlines", sel(0, 8), sel(13, 20)},
		{"all newlines", "\n\n\n\n\n", sel(0, 0), sel(5, 5)},
		{"space block after a newline", "\n   \n   \n Jumping", sel(0, 0), sel(1, 4)},
		{"next space block", "\n   \n   \n Jumping", sel(1, 4), sel(5, 8)},
		// "привет" is 12 bytes: the block lands on "т" (10)
		{"cyrillic", "привет мир", sel(0, 0), sel(0, 12)},
		{"cyrillic next word", "привет мир", sel(0, 12), sel(12, 19)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, NextWordEnd(text.New([]byte(c.content)), c.from))
		})
	}
}
