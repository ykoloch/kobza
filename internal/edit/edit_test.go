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
