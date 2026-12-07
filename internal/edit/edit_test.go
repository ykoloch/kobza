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

// OpenBelow starts a new line after the block's line, with that line's
// indent copied, and puts the cursor at its end, ready to type.
func TestOpenBelow(t *testing.T) {
	at := func(off int) text.Range { return text.Range{Anchor: off, Head: off} }

	cases := []struct {
		name    string
		content string
		r       text.Range
		want    string
		wantSel text.Range
	}{
		{"middle of a line", "ab\ncd", at(1), "ab\n\ncd", at(3)},
		{"last line", "ab", at(0), "ab\n", at(3)},
		{"empty buffer", "", at(0), "\n", at(1)},
		// the indent is copied as is, tabs and spaces alike
		{"indent copied", "  ab\ncd", at(3), "  ab\n  \ncd", at(7)},
		{"tab indent", "\tab", at(1), "\tab\n\t", at(5)},
		// on the '\n' the block is still on its line
		{"on '\\n'", "ab\ncd", at(2), "ab\n\ncd", at(3)},
		// [0,4) ends on "c": the block's line is line 1
		{"selection into the next line", "ab\ncd", text.Range{Anchor: 0, Head: 4}, "ab\ncd\n", at(6)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := text.New([]byte(c.content))
			got := OpenBelow(buf, c.r)
			require.Equal(t, c.want, buf.String())
			require.Equal(t, c.wantSel, got)
		})
	}
}

// OpenAbove starts a new line before the block's line, with its indent
// copied; the old line moves down.
func TestOpenAbove(t *testing.T) {
	at := func(off int) text.Range { return text.Range{Anchor: off, Head: off} }

	cases := []struct {
		name    string
		content string
		r       text.Range
		want    string
		wantSel text.Range
	}{
		{"first line", "ab\ncd", at(1), "\nab\ncd", at(0)},
		{"second line", "ab\ncd", at(4), "ab\n\ncd", at(3)},
		{"empty buffer", "", at(0), "\n", at(0)},
		{"indent copied", "x\n  ab", at(5), "x\n  \n  ab", at(4)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := text.New([]byte(c.content))
			got := OpenAbove(buf, c.r)
			require.Equal(t, c.want, buf.String())
			require.Equal(t, c.wantSel, got)
		})
	}
}

// Replace swaps each rune of [From, To) for the given text: the selection
// keeps its rune count (not its byte count) and its direction.
func TestReplace(t *testing.T) {
	sel := func(anchor, head int) text.Range { return text.Range{Anchor: anchor, Head: head} }

	cases := []struct {
		name    string
		content string
		r       text.Range
		with    string
		want    string
		wantSel text.Range
	}{
		{"word", "foo bar", sel(0, 3), "x", "xxx bar", sel(0, 3)},
		{"backward keeps direction", "foo bar", sel(3, 0), "x", "xxx bar", sel(3, 0)},
		// 2 runes of 2 bytes each become 2 runes of 1 byte: Head moves 4 -> 2
		{"cyrillic to ascii shrinks", "привет", sel(0, 4), "x", "xxивет", sel(0, 2)},
		// 2 one-byte runes become 2 two-byte ones: Head moves 2 -> 4
		{"ascii to cyrillic grows", "ab", sel(0, 2), "я", "яя", sel(0, 4)},
		{"cursor takes the rune under it", "abc", sel(1, 1), "X", "aXc", sel(1, 1)},
		{"cursor on cyrillic takes both bytes", "привет", sel(0, 0), "x", "xривет", sel(0, 0)},
		// Enter: every selected rune becomes a line break
		{"newline", "ab", sel(0, 2), "\n", "\n\n", sel(0, 2)},
		{"nothing under the cursor at EOF", "abc", sel(3, 3), "X", "abc", sel(3, 3)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := text.New([]byte(c.content))
			got := Replace(buf, c.r, c.with)
			require.Equal(t, c.want, buf.String())
			require.Equal(t, c.wantSel, got)
		})
	}
}

// Paste: p goes after the selection, P before it; the new text is selected.
func TestPaste(t *testing.T) {
	sel := func(anchor, head int) text.Range { return text.Range{Anchor: anchor, Head: head} }

	cases := []struct {
		name    string
		content string
		r       text.Range
		value   string
		after   bool
		want    string
		wantSel text.Range
	}{
		{"after a selection", "foo bar", sel(0, 3), "XY", true, "fooXY bar", sel(3, 5)},
		{"before a selection", "foo bar", sel(4, 7), "XY", false, "foo XYbar", sel(4, 6)},
		// the bare cursor is the rune under it: p goes after that rune
		{"after the rune under the cursor", "abc", sel(1, 1), "X", true, "abXc", sel(2, 3)},
		{"before the cursor", "abc", sel(1, 1), "X", false, "aXbc", sel(1, 2)},
		{"at EOF", "abc", sel(3, 3), "X", true, "abcX", sel(3, 4)},
		{"backward selection keeps direction", "foo bar", sel(3, 0), "XY", true, "fooXY bar", sel(5, 3)},
		// linewise: the value ends with a break, so it is lines, not a splice
		{"line after", "ab\ncd", sel(0, 1), "xy\n", true, "ab\nxy\ncd", sel(3, 6)},
		{"line before", "ab\ncd", sel(4, 4), "xy\n", false, "ab\nxy\ncd", sel(3, 6)},
		// a selection ending right after its last '\n' doesn't reach into the next line
		{"line after a selected line", "ab\ncd\nef", sel(0, 3), "xy\n", true, "ab\nxy\ncd\nef", sel(3, 6)},
		{"line after the last line", "ab\ncd\n", sel(3, 4), "xy\n", true, "ab\ncd\nxy\n", sel(6, 9)},
		{"cyrillic bytes", "привет", sel(0, 2), "я", true, "пяривет", sel(2, 4)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := text.New([]byte(c.content))
			got := Paste(buf, c.r, c.value, c.after)
			require.Equal(t, c.want, buf.String())
			require.Equal(t, c.wantSel, got)
		})
	}
}

// Overwrite swaps the selection for the value and selects the value.
func TestOverwrite(t *testing.T) {
	sel := func(anchor, head int) text.Range { return text.Range{Anchor: anchor, Head: head} }

	buf := text.New([]byte("foo bar"))
	require.Equal(t, sel(0, 2), Overwrite(buf, sel(0, 3), "XY"))
	require.Equal(t, "XY bar", buf.String())

	// a bare cursor swaps the rune under it
	buf = text.New([]byte("abc"))
	require.Equal(t, sel(1, 3), Overwrite(buf, sel(1, 1), "XY"))
	require.Equal(t, "aXYc", buf.String())

	buf = text.New([]byte("foo bar"))
	require.Equal(t, sel(2, 0), Overwrite(buf, sel(3, 0), "XY"))
}
