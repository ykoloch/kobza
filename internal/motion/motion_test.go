package motion

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// Right moves one rune forward from the visible cursor and collapses the
// range. It ignores line boundaries (a '\n' is just a rune) and stops at
// Len: the position past the last byte, where you append.
func TestRight(t *testing.T) {
	cases := []struct {
		name    string
		content string
		r       text.Range
		want    text.Range
	}{
		{"empty buffer stays", "", text.Range{}, text.Range{}},
		{"one step", "abc", text.Range{Anchor: 0, Head: 0}, text.Range{Anchor: 1, Head: 1}},
		{"onto the end of buffer", "abc", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 3, Head: 3}},
		{"end of buffer stays", "abc", text.Range{Anchor: 3, Head: 3}, text.Range{Anchor: 3, Head: 3}},
		// end of line -> the '\n' cell -> start of the next line
		{"onto the newline", "a\nb", text.Range{Anchor: 0, Head: 0}, text.Range{Anchor: 1, Head: 1}},
		{"across the newline", "a\nb", text.Range{Anchor: 1, Head: 1}, text.Range{Anchor: 2, Head: 2}},
		// "п" is 2 bytes: one step jumps over both, never into the middle
		{"cyrillic is one step", "пр", text.Range{Anchor: 0, Head: 0}, text.Range{Anchor: 2, Head: 2}},
		// an invalid byte is one step of width 1, like Draw shows it as one cell
		{"invalid byte is one step", "\xffa", text.Range{Anchor: 0, Head: 0}, text.Range{Anchor: 1, Head: 1}},
		// a selection: start from Cursor(), not from Head, then collapse
		{"forward selection", "abcd", text.Range{Anchor: 0, Head: 3}, text.Range{Anchor: 3, Head: 3}},
		{"backward selection", "abcd", text.Range{Anchor: 3, Head: 0}, text.Range{Anchor: 1, Head: 1}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := text.New([]byte(c.content))
			require.Equal(t, c.want, Right(buf, c.r))
		})
	}
}

// Left is the mirror of Right: one rune back from the visible cursor,
// collapsed, crossing line ends, and stopping at 0.
func TestLeft(t *testing.T) {
	cases := []struct {
		name    string
		content string
		r       text.Range
		want    text.Range
	}{
		{"empty buffer stays", "", text.Range{}, text.Range{}},
		{"start of buffer stays", "abc", text.Range{Anchor: 0, Head: 0}, text.Range{Anchor: 0, Head: 0}},
		{"one step", "abc", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 1, Head: 1}},
		{"off the end of buffer", "abc", text.Range{Anchor: 3, Head: 3}, text.Range{Anchor: 2, Head: 2}},
		// start of line -> the '\n' cell of the previous line
		{"across the newline", "a\nb", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 1, Head: 1}},
		// the rune BEFORE the cursor decides the step: "п" is 2 bytes
		{"cyrillic is one step", "пр", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 0, Head: 0}},
		{"cyrillic from the end", "пр", text.Range{Anchor: 4, Head: 4}, text.Range{Anchor: 2, Head: 2}},
		// mixed widths: the rune before the cursor is "п" (2 bytes), not "a"
		{"cyrillic after ascii", "aп", text.Range{Anchor: 3, Head: 3}, text.Range{Anchor: 1, Head: 1}},
		{"invalid byte is one step", "a\xff", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 1, Head: 1}},
		// a selection: start from Cursor(), not from Head, then collapse
		{"forward selection", "abcd", text.Range{Anchor: 0, Head: 3}, text.Range{Anchor: 1, Head: 1}},
		{"backward selection", "abcd", text.Range{Anchor: 3, Head: 1}, text.Range{Anchor: 0, Head: 0}},
		// the cursor is on "т" (10): one step left is "е" (8), not "т" itself
		{"forward selection ending in cyrillic", "привет", text.Range{Anchor: 0, Head: 12}, text.Range{Anchor: 8, Head: 8}},
		// nowhere to go, but navigation still drops the selection
		{"selection at start collapses", "abcd", text.Range{Anchor: 3, Head: 0}, text.Range{Anchor: 0, Head: 0}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := text.New([]byte(c.content))
			require.Equal(t, c.want, Left(buf, c.r))
		})
	}
}

// at is a collapsed range on offset with no goal column: what h/l leave.
func at(offset int) text.Range {
	return text.Range{Anchor: offset, Head: offset}
}

// goal is a collapsed range on offset aiming for screen column col: what
// j/k leave.
func goal(offset, col int) text.Range {
	return text.Range{Anchor: offset, Head: offset, GoalCol: col, HasGoal: true}
}

// Down moves to the next line at the same screen column (not the same
// line offset), collapsed. A next line too short for that column clamps
// to its end: the '\n' cell, or Len on the last line. On the last line
// it stays put. A move remembers the column it aimed for as the goal.
func TestDown(t *testing.T) {
	cases := []struct {
		name    string
		content string
		r       text.Range
		want    text.Range
	}{
		{"empty buffer stays", "", at(0), at(0)},
		{"last line stays", "ab\ncd", at(4), at(4)},
		// nowhere to go, but navigation still drops the selection
		{"selection on last line collapses", "abcd", text.Range{Anchor: 0, Head: 3}, at(2)},
		{"same column", "abc\ndef", at(1), goal(5, 1)},
		// the '\n' cell is column 3; the last line has no '\n', so Len
		{"from the newline cell", "abc\ndef", at(3), goal(7, 3)},
		// column 3 doesn't exist on "x": clamp to its '\n' cell, but the
		// goal stays 3
		{"short line clamps", "abcd\nx\ny", at(3), goal(6, 3)},
		{"onto an empty line", "ab\n\ncd", at(1), goal(3, 1)},
		{"onto the empty last line", "ab\n", at(0), goal(3, 0)},
		// 'x' after a tab is column 4, so 'e', not 'b' (line offset 1)
		{"from after a tab", "\tx\nabcdef", at(1), goal(7, 4)},
		// column 2 is inside the tab's span: land on the tab
		{"into a tab", "abc\n\tx", at(2), goal(4, 2)},
		// 'р' is line offset 2 but column 1: lands on 'b', not past it
		{"from cyrillic", "пр\nabc", at(2), goal(6, 1)},
		// a selection: start from Cursor(), not from Head, then collapse
		{"forward selection", "abc\ndef", text.Range{Anchor: 0, Head: 2}, goal(5, 1)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := text.New([]byte(c.content))
			require.Equal(t, c.want, Down(buf, c.r))
		})
	}
}

// Up is the mirror of Down: the previous line at the same screen column,
// clamped to that line's end, collapsed. On the first line it stays put.
func TestUp(t *testing.T) {
	cases := []struct {
		name    string
		content string
		r       text.Range
		want    text.Range
	}{
		{"empty buffer stays", "", at(0), at(0)},
		{"first line stays", "ab\ncd", at(1), at(1)},
		// nowhere to go, but navigation still drops the selection
		{"selection on first line collapses", "abcd", text.Range{Anchor: 0, Head: 3}, at(2)},
		{"same column", "abc\ndef", at(5), goal(1, 1)},
		// Len is column 3 of the last line: lands on the '\n' cell above
		{"from the end of buffer", "abc\ndef", at(7), goal(3, 3)},
		// 'd' is column 3; "x" is too short: clamp to its '\n' cell
		{"short line clamps", "x\nabcd", at(5), goal(1, 3)},
		{"onto an empty line", "\nab", at(2), goal(0, 1)},
		// 'x' after a tab is column 4, so 'e', not 'b' (line offset 1)
		{"from after a tab", "abcdef\n\tx", at(8), goal(4, 4)},
		// 'c' is column 2, inside the tab's span: land on the tab
		{"into a tab", "\tx\nabc", at(5), goal(0, 2)},
		// 'р' is line offset 2 but column 1: lands on 'b'
		{"from cyrillic", "abc\nпр", at(6), goal(1, 1)},
		// a backward selection's Cursor() is Head itself
		{"backward selection", "abc\ndef", text.Range{Anchor: 6, Head: 4}, goal(0, 0)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := text.New([]byte(c.content))
			require.Equal(t, c.want, Up(buf, c.r))
		})
	}
}

// The sticky column: a goal column survives a short line in between, and
// it is aimed for in screen cells, not line offsets. A horizontal move
// forgets it, so the next j/k measures afresh.
func TestGoalColumn(t *testing.T) {
	// three lines: "abcdef" at 0, "ab" at 7, "abcdef" at 10
	const content = "abcdef\nab\nabcdef"
	buf := text.New([]byte(content))

	t.Run("down through a short line comes back", func(t *testing.T) {
		r := Down(buf, at(5)) // 'f', column 5 -> clamped to the '\n' of "ab"
		require.Equal(t, goal(9, 5), r)
		require.Equal(t, goal(15, 5), Down(buf, r)) // back to column 5: 'f'
	})

	t.Run("up through a short line comes back", func(t *testing.T) {
		r := Up(buf, at(15))
		require.Equal(t, goal(9, 5), r)
		require.Equal(t, goal(5, 5), Up(buf, r))
	})

	// the goal wins over where the cursor actually is (column 2, the '\n')
	t.Run("goal wins over the current column", func(t *testing.T) {
		require.Equal(t, goal(15, 5), Down(buf, goal(9, 5)))
	})

	// h lands on 'b' (column 1) with no goal: j measures column 1 afresh
	t.Run("a horizontal move forgets the goal", func(t *testing.T) {
		r := Left(buf, goal(9, 5))
		require.Equal(t, at(8), r)
		require.Equal(t, goal(11, 1), Down(buf, r))
	})

	// the goal is in cells: 'x' after a tab is column 4, through "ab" and
	// onto a long line it lands on column 4 ('e'), not line offset 1
	t.Run("goal is a screen column", func(t *testing.T) {
		buf := text.New([]byte("\tx\nab\nabcdefgh"))
		r := Down(buf, at(1))
		require.Equal(t, goal(5, 4), r)
		require.Equal(t, goal(10, 4), Down(buf, r))
	})
}

// At the buffer's edge j/k stay put but keep the goal: an extra j at the
// bottom must not make the next k forget where it was aiming.
func TestGoalColumnAtEdge(t *testing.T) {
	// "abcdef" at 0, "ab" at 7: the short line is the last one
	buf := text.New([]byte("abcdef\nab"))

	t.Run("down at the last line keeps the goal", func(t *testing.T) {
		require.Equal(t, goal(9, 5), Down(buf, goal(9, 5)))
	})

	t.Run("up at the first line keeps the goal", func(t *testing.T) {
		require.Equal(t, goal(1, 5), Up(buf, goal(1, 5)))
	})

	// j onto "ab", one j too many, then k: back to column 5, 'f'
	t.Run("goal survives an extra j", func(t *testing.T) {
		r := Down(buf, at(5))
		r = Down(buf, r)
		require.Equal(t, goal(5, 5), Up(buf, r))
	})

	// no goal to keep: the edge doesn't invent one
	t.Run("no goal stays no goal", func(t *testing.T) {
		require.Equal(t, at(9), Down(buf, at(9)))
	})
}

// Repeat runs a motion exactly n times, each step fed the previous range.
// It doesn't span: 3w via Repeat selects the 3rd word only, like Helix.
func TestRepeat(t *testing.T) {
	sel := func(anchor, head int) text.Range { return text.Range{Anchor: anchor, Head: head} }

	cases := []struct {
		name    string
		m       Motion
		content string
		r       text.Range
		n       int
		want    text.Range
	}{
		{"zero leaves r", Down, "a\nb\nc\nd", at(0), 0, at(0)},
		{"negative leaves r", Down, "a\nb\nc\nd", at(0), -2, at(0)},
		{"one is a single step", Down, "a\nb\nc\nd", at(0), 1, goal(2, 0)},
		// n steps, not n+1: line 3 ('d' at 6), not past it
		{"three steps down", Down, "a\nb\nc\nd", at(0), 3, goal(6, 0)},
		// the goal column carries across steps: "x" clamps, "abcd" restores it
		{"goal survives a short line", Down, "abcd\nx\nabcd", at(3), 2, goal(10, 3)},
		{"past the end stays", Down, "a\nb", at(0), 5, goal(2, 0)},
		{"right three runes", Right, "abcdef", at(0), 3, at(3)},
		// each step replaces the selection: only the last word is selected
		{"word steps replace", NextWordStart, "foo bar baz qux", sel(0, 0), 3, sel(8, 12)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := text.New([]byte(c.content))
			require.Equal(t, c.want, Repeat(c.m, buf, c.r, c.n))
		})
	}
}

// Repeat calls the motion exactly n times: an off-by-one shows here even
// when the motion stops moving at the buffer's edge.
func TestRepeatCallCount(t *testing.T) {
	calls := 0
	count := func(_ *text.Buffer, r text.Range) text.Range { calls++; return r }
	Repeat(count, text.New(nil), text.Range{}, 3)
	require.Equal(t, 3, calls)
}

// Span runs a motion n times like Repeat, but selects the whole way: the
// first step's Anchor to the last step's Head (3w selects 3 words).
func TestSpan(t *testing.T) {
	sel := func(anchor, head int) text.Range { return text.Range{Anchor: anchor, Head: head} }

	cases := []struct {
		name    string
		m       Motion
		content string
		r       text.Range
		n       int
		want    text.Range
	}{
		{"zero leaves r", NextWordStart, "foo bar", sel(0, 0), 0, sel(0, 0)},
		{"negative leaves r", NextWordStart, "foo bar", sel(0, 0), -1, sel(0, 0)},
		{"one is a single step", NextWordStart, "foo bar", sel(0, 0), 1, sel(0, 4)},
		// Repeat would give [8, 12): only "baz "
		{"3w selects three words", NextWordStart, "foo bar baz qux", sel(0, 0), 3, sel(0, 12)},
		// backward: Anchor stays at the first step's 12, Head walks to 0
		{"3b selects back three words", PrevWordStart, "foo bar baz qux", sel(12, 12), 3, sel(12, 0)},
		{"3e selects to the third word end", NextWordEnd, "foo bar baz qux", sel(0, 0), 3, sel(0, 11)},
		// the anchor comes from the first step, not from r: after a w,
		// "foo " is the old object and 2w starts at "bar"
		{"anchor from the first step", NextWordStart, "foo bar baz", sel(0, 4), 2, sel(4, 11)},
		// whitespace under the cursor is the first step's object, like w
		{"leading whitespace", NextWordStart, "   foo bar baz", sel(0, 0), 2, sel(0, 7)},
		{"crosses a line end", NextWordStart, "foo\nbar baz", sel(0, 0), 2, sel(0, 8)},
		{"more than there is stops at Len", NextWordStart, "foo bar", sel(0, 0), 5, sel(0, 7)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := text.New([]byte(c.content))
			require.Equal(t, c.want, Span(c.m, buf, c.r, c.n))
		})
	}
}

// Deselect collapses onto the cursor block: the last selected rune of a
// forward range, Head of a backward one. Never a half rune, never < 0.
func TestDeselect(t *testing.T) {
	sel := func(anchor, head int) text.Range { return text.Range{Anchor: anchor, Head: head} }

	cases := []struct {
		name    string
		content string
		r       text.Range
		want    text.Range
	}{
		{"empty buffer", "", sel(0, 0), at(0)},
		{"already collapsed", "foo", sel(1, 1), at(1)},
		// [0, 4) is "foo ": the block sits on the space at 3
		{"forward", "foo bar", sel(0, 4), at(3)},
		// after 3b the block is on the left end: it must not jump right
		{"backward", "foo bar baz", sel(11, 0), at(0)},
		// "т" is bytes 10-11: To-1 = 11 would be half of it
		{"forward after cyrillic", "привет", sel(0, 12), at(10)},
		{"drops the goal", "abc", goal(2, 2), at(2)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, Deselect(text.New([]byte(c.content)), c.r))
		})
	}
}

// LineEnd selects [cursor, line end): the block lands on the line's last
// rune, the '\n' stays out. It works from the block, not from Head.
func TestLineEnd(t *testing.T) {
	cases := []struct {
		name    string
		content string
		r       text.Range
		want    text.Range
	}{
		{"line start", "abc\nd", text.Range{Anchor: 0, Head: 0}, text.Range{Anchor: 0, Head: 3}},
		{"middle", "abc\nd", text.Range{Anchor: 1, Head: 1}, text.Range{Anchor: 1, Head: 3}},
		// on the '\n' or at the end of the buffer: nothing to select
		{"on '\\n'", "abc\nd", text.Range{Anchor: 3, Head: 3}, text.Range{Anchor: 3, Head: 3}},
		{"last line", "abc\nde", text.Range{Anchor: 4, Head: 4}, text.Range{Anchor: 4, Head: 6}},
		{"end of buffer", "ab", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 2, Head: 2}},
		{"empty line", "a\n\nb", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 2, Head: 2}},
		// bytes: "пр" ends at 4
		{"cyrillic", "пр\nx", text.Range{Anchor: 0, Head: 0}, text.Range{Anchor: 0, Head: 4}},
		// [0,5) ends on "d": the block's line is line 1
		{"from a selection's block", "abc\nde\n", text.Range{Anchor: 0, Head: 5}, text.Range{Anchor: 4, Head: 6}},
		{"drops the goal column", "abc", text.Range{Anchor: 0, Head: 0, GoalCol: 7, HasGoal: true}, text.Range{Anchor: 0, Head: 3}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := LineEnd(text.New([]byte(c.content)), c.r)
			require.Equal(t, c.want, got)
		})
	}
}

// LineStart selects [line start, block) backwards: the block lands on the
// line start, the rune it stood on stays out (ghd keeps it).
func TestLineStart(t *testing.T) {
	cases := []struct {
		name    string
		content string
		r       text.Range
		want    text.Range
	}{
		{"middle", "abc\nd", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 2, Head: 0}},
		{"already at the start", "abc\nd", text.Range{Anchor: 0, Head: 0}, text.Range{Anchor: 0, Head: 0}},
		{"second line", "abc\nde", text.Range{Anchor: 5, Head: 5}, text.Range{Anchor: 5, Head: 4}},
		// on the '\n': the whole line's text before it
		{"on '\\n'", "abc\nd", text.Range{Anchor: 3, Head: 3}, text.Range{Anchor: 3, Head: 0}},
		{"end of buffer", "ab", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 2, Head: 0}},
		// bytes: "р" starts at 2
		{"cyrillic", "пр", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 2, Head: 0}},
		// [0,5) ends on "d": the block's line is line 1
		{"from a selection's block", "abc\nde\n", text.Range{Anchor: 0, Head: 5}, text.Range{Anchor: 4, Head: 4}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, LineStart(text.New([]byte(c.content)), c.r))
		})
	}
}

// FirstNonBlank goes to the line's first rune that isn't a space or a tab:
// from after it, it selects back like LineStart; from the indent, it puts
// an empty cursor on it. A blank line's target is its end.
func TestFirstNonBlank(t *testing.T) {
	cases := []struct {
		name    string
		content string
		r       text.Range
		want    text.Range
	}{
		{"from after it", "  abc", text.Range{Anchor: 4, Head: 4}, text.Range{Anchor: 4, Head: 2}},
		{"from the indent", "  abc", text.Range{Anchor: 0, Head: 0}, text.Range{Anchor: 2, Head: 2}},
		{"already on it", "  abc", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 2, Head: 2}},
		{"tabs", "\t\tx", text.Range{Anchor: 0, Head: 0}, text.Range{Anchor: 2, Head: 2}},
		{"no indent", "abc", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 2, Head: 0}},
		{"second line", "a\n  bc", text.Range{Anchor: 5, Head: 5}, text.Range{Anchor: 5, Head: 4}},
		// the next line's text doesn't count: the target stays on this line
		{"blank line", "   \nx", text.Range{Anchor: 0, Head: 0}, text.Range{Anchor: 3, Head: 3}},
		{"empty line", "a\n\nb", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 2, Head: 2}},
		{"empty buffer", "", text.Range{Anchor: 0, Head: 0}, text.Range{Anchor: 0, Head: 0}},
		// bytes: "п" starts at 1 after one space, "р" at 3
		{"cyrillic", " пр", text.Range{Anchor: 3, Head: 3}, text.Range{Anchor: 3, Head: 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, FirstNonBlank(text.New([]byte(c.content)), c.r))
		})
	}
}

// FileStart puts an empty cursor at 0, whatever was selected: a jump, not
// a path (gg is navigation, like ge).
func TestFileStart(t *testing.T) {
	cases := []struct {
		name    string
		content string
		r       text.Range
	}{
		{"from a later line", "ab\ncd", text.Range{Anchor: 4, Head: 4}},
		{"already at the start", "ab", text.Range{Anchor: 0, Head: 0}},
		{"from a selection", "ab\ncd", text.Range{Anchor: 0, Head: 4}},
		{"drops the goal column", "ab\ncd", text.Range{Anchor: 4, Head: 4, GoalCol: 7, HasGoal: true}},
		{"empty buffer", "", text.Range{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, text.Range{}, FileStart(text.New([]byte(c.content)), c.r))
		})
	}
}

// LastLine puts an empty cursor at the last line's start; a final '\n'
// doesn't make an empty line to land on.
func TestLastLine(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    int
	}{
		{"no final newline", "ab\ncd", 3},
		{"final newline", "ab\ncd\n", 3},
		{"one line", "abc", 0},
		{"empty buffer", "", 0},
		// a real empty line before the final '\n' still counts
		{"blank last line", "ab\n\n", 3},
		{"cyrillic", "пр\nx", 5},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := LastLine(text.New([]byte(c.content)), text.Range{Anchor: 1, Head: 0})
			require.Equal(t, text.Range{Anchor: c.want, Head: c.want}, got)
		})
	}
}

// x selects the whole line with its '\n'; pressed again it takes the next
// line too, a count takes that many at once, and the last line (no '\n')
// stops at the end of the file.
func TestLines(t *testing.T) {
	buf := text.New([]byte("one\ntwo\nthree"))
	at := func(off int) text.Range { return text.Range{Anchor: off, Head: off} }

	r := Lines(buf, at(5), 1)
	require.Equal(t, text.Range{Anchor: 4, Head: 8}, r, "the line under the cursor")
	r = Lines(buf, r, 1)
	require.Equal(t, text.Range{Anchor: 4, Head: 13}, r, "grown by the next line")
	require.Equal(t, r, Lines(buf, r, 1), "nothing below: stays")

	require.Equal(t, text.Range{Anchor: 0, Head: 8}, Lines(buf, at(1), 2), "2x from the first line")
	require.Equal(t, text.Range{Anchor: 0, Head: 13}, Lines(buf, at(1), 9), "a big count stops at the end")

	// a selection inside a line becomes the whole line; one across two, both
	require.Equal(t, text.Range{Anchor: 0, Head: 4}, Lines(buf, text.Range{Anchor: 1, Head: 3}, 1))
	require.Equal(t, text.Range{Anchor: 0, Head: 8}, Lines(buf, text.Range{Anchor: 1, Head: 6}, 1))
}
