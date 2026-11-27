package edit

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// Delete cuts [From, To) and collapses the selection to From: whatever
// was right of the cut has moved left onto it. Direction doesn't matter.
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
