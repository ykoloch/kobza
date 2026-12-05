package edit

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// Delete cuts [From, To), or the rune under an empty selection's cursor,
// and collapses to From. Direction doesn't matter.
func TestDelete(t *testing.T) {
	sel := func(anchor, head int) text.Range { return text.Range{Anchor: anchor, Head: head} }

	cases := []struct {
		name    string
		content string
		r       text.Range
		want    string
		wantSel text.Range
	}{
		{"word with its space", "foo bar baz", sel(0, 4), "bar baz", sel(0, 0)},
		// {4, 0} would be a no-op as buf.Delete(4, 0): From/To order it
		{"backward selection", "foo bar baz", sel(4, 0), "bar baz", sel(0, 0)},
		{"middle", "foo bar baz", sel(4, 8), "foo baz", sel(4, 4)},
		// the old Head (11) is past the new Len (7): it must not survive
		{"to the end", "foo bar baz", sel(4, 11), "foo ", sel(4, 4)},
		{"whole buffer", "foo", sel(0, 3), "", sel(0, 0)},
		// a selected '\n' joins the lines
		{"across a line end", "ab\ncd", sel(1, 4), "ad", sel(1, 1)},
		{"cyrillic", "привет", sel(0, 4), "ивет", sel(0, 0)},
		// the goal column belongs to j/k: a deletion drops it
		// empty: the rune under the cursor block goes (Helix's min_width_1)
		{"cursor deletes the rune under it", "foo bar", sel(3, 3), "foobar", sel(3, 3)},
		{"cursor on cyrillic takes both bytes", "привет", sel(0, 0), "ривет", sel(0, 0)},
		// the block on the '\n' cell: the lines join
		{"cursor on the newline joins lines", "ab\ncd", sel(2, 2), "abcd", sel(2, 2)},
		{"cursor on the last rune", "abc", sel(2, 2), "ab", sel(2, 2)},
		// nothing under the block at EOF: nothing goes
		{"cursor at EOF deletes nothing", "abc", sel(3, 3), "abc", sel(3, 3)},
		{"empty buffer", "", sel(0, 0), "", sel(0, 0)},
		{"drops the goal", "abc\ndef", text.Range{Anchor: 4, Head: 5, GoalCol: 3, HasGoal: true}, "abc\nef", sel(4, 4)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := text.New([]byte(c.content))
			got := Delete(buf, c.r)
			require.Equal(t, c.want, buf.String(), "buffer")
			require.Equal(t, c.wantSel, got, "selection")
		})
	}
}

// Insert puts s in at the cursor, before the rune under it, and leaves
// the cursor right after s: typing "ab" one rune at a time reads "ab".
// The cursor moves by s's length in bytes, not by 1.
func TestInsert(t *testing.T) {
	at := func(off int) text.Range { return text.Range{Anchor: off, Head: off} }

	cases := []struct {
		name    string
		content string
		r       text.Range
		s       string
		want    string
		wantSel text.Range
	}{
		{"middle", "foo bar", at(3), "X", "fooX bar", at(4)},
		{"start of buffer", "foo", at(0), "X", "Xfoo", at(1)},
		{"end of buffer", "foo", at(3), "X", "fooX", at(4)},
		{"empty buffer", "", at(0), "X", "X", at(1)},
		// "п" is 2 bytes: the cursor lands after both, not in between
		{"cyrillic advances by bytes", "ab", at(1), "п", "aпb", at(3)},
		// offset 2 is the start of "р" in "привет": "x" goes between runes
		{"between cyrillic runes", "привет", at(2), "x", "пxривет", at(3)},
		// Enter: the line splits, the cursor starts the new one
		{"newline splits the line", "ab", at(1), "\n", "a\nb", at(2)},
		{"tab", "ab", at(0), "\t", "\tab", at(1)},
		// the goal column belongs to j/k: typing drops it
		{"drops the goal column", "foo", text.Range{Anchor: 1, Head: 1, GoalCol: 7, HasGoal: true}, "X", "fXoo", at(2)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := text.New([]byte(c.content))
			got := Insert(buf, c.r, c.s)
			require.Equal(t, c.want, buf.String())
			require.Equal(t, c.wantSel, got)
		})
	}
}

// Backspace cuts the whole rune before the cursor, however many bytes it
// takes, and the cursor steps back onto where it started.
func TestBackspace(t *testing.T) {
	at := func(off int) text.Range { return text.Range{Anchor: off, Head: off} }

	cases := []struct {
		name    string
		content string
		r       text.Range
		want    string
		wantSel text.Range
	}{
		{"middle", "abc", at(2), "ac", at(1)},
		{"end of buffer", "abc", at(3), "ab", at(2)},
		// nothing before the cursor: no-op
		{"start of buffer", "abc", at(0), "abc", at(0)},
		{"empty buffer", "", at(0), "", at(0)},
		// "п" is 2 bytes: both go, the cursor moves back by 2
		{"cyrillic rune", "aпb", at(3), "ab", at(1)},
		// at the start of a line it joins the line with the one above
		{"joins lines", "a\nb", at(2), "ab", at(1)},
		{"tab", "\tx", at(1), "x", at(0)},
		{"drops the goal column", "abc", text.Range{Anchor: 2, Head: 2, GoalCol: 7, HasGoal: true}, "ac", at(1)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := text.New([]byte(c.content))
			got := Backspace(buf, c.r)
			require.Equal(t, c.want, buf.String())
			require.Equal(t, c.wantSel, got)
		})
	}
}
