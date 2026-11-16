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
		{"invalid byte is one step", "a\xff", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 1, Head: 1}},
		// a selection: start from Cursor(), not from Head, then collapse
		{"forward selection", "abcd", text.Range{Anchor: 0, Head: 3}, text.Range{Anchor: 1, Head: 1}},
		{"backward selection", "abcd", text.Range{Anchor: 3, Head: 1}, text.Range{Anchor: 0, Head: 0}},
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

// Down moves to the next line at the same screen column (not the same
// line offset), collapsed. A next line too short for that column clamps
// to its end: the '\n' cell, or Len on the last line. On the last line
// it stays put.
func TestDown(t *testing.T) {
	cases := []struct {
		name    string
		content string
		r       text.Range
		want    text.Range
	}{
		{"empty buffer stays", "", text.Range{}, text.Range{}},
		{"last line stays", "ab\ncd", text.Range{Anchor: 4, Head: 4}, text.Range{Anchor: 4, Head: 4}},
		// nowhere to go, but navigation still drops the selection
		{"selection on last line collapses", "abcd", text.Range{Anchor: 0, Head: 3}, text.Range{Anchor: 2, Head: 2}},
		{"same column", "abc\ndef", text.Range{Anchor: 1, Head: 1}, text.Range{Anchor: 5, Head: 5}},
		// the '\n' cell is column 3; the last line has no '\n', so Len
		{"from the newline cell", "abc\ndef", text.Range{Anchor: 3, Head: 3}, text.Range{Anchor: 7, Head: 7}},
		// column 3 doesn't exist on "x": clamp to its '\n' cell
		{"short line clamps", "abcd\nx\ny", text.Range{Anchor: 3, Head: 3}, text.Range{Anchor: 6, Head: 6}},
		{"onto an empty line", "ab\n\ncd", text.Range{Anchor: 1, Head: 1}, text.Range{Anchor: 3, Head: 3}},
		{"onto the empty last line", "ab\n", text.Range{Anchor: 0, Head: 0}, text.Range{Anchor: 3, Head: 3}},
		// 'x' after a tab is column 4, so 'e', not 'b' (line offset 1)
		{"from after a tab", "\tx\nabcdef", text.Range{Anchor: 1, Head: 1}, text.Range{Anchor: 7, Head: 7}},
		// column 2 is inside the tab's span: land on the tab
		{"into a tab", "abc\n\tx", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 4, Head: 4}},
		// 'р' is line offset 2 but column 1: lands on 'b', not past it
		{"from cyrillic", "пр\nabc", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 6, Head: 6}},
		// a selection: start from Cursor(), not from Head, then collapse
		{"forward selection", "abc\ndef", text.Range{Anchor: 0, Head: 2}, text.Range{Anchor: 5, Head: 5}},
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
		{"empty buffer stays", "", text.Range{}, text.Range{}},
		{"first line stays", "ab\ncd", text.Range{Anchor: 1, Head: 1}, text.Range{Anchor: 1, Head: 1}},
		// nowhere to go, but navigation still drops the selection
		{"selection on first line collapses", "abcd", text.Range{Anchor: 0, Head: 3}, text.Range{Anchor: 2, Head: 2}},
		{"same column", "abc\ndef", text.Range{Anchor: 5, Head: 5}, text.Range{Anchor: 1, Head: 1}},
		// Len is column 3 of the last line: lands on the '\n' cell above
		{"from the end of buffer", "abc\ndef", text.Range{Anchor: 7, Head: 7}, text.Range{Anchor: 3, Head: 3}},
		// 'd' is column 3; "x" is too short: clamp to its '\n' cell
		{"short line clamps", "x\nabcd", text.Range{Anchor: 5, Head: 5}, text.Range{Anchor: 1, Head: 1}},
		{"onto an empty line", "\nab", text.Range{Anchor: 2, Head: 2}, text.Range{Anchor: 0, Head: 0}},
		// 'x' after a tab is column 4, so 'e', not 'b' (line offset 1)
		{"from after a tab", "abcdef\n\tx", text.Range{Anchor: 8, Head: 8}, text.Range{Anchor: 4, Head: 4}},
		// 'c' is column 2, inside the tab's span: land on the tab
		{"into a tab", "\tx\nabc", text.Range{Anchor: 5, Head: 5}, text.Range{Anchor: 0, Head: 0}},
		// 'р' is line offset 2 but column 1: lands on 'b'
		{"from cyrillic", "abc\nпр", text.Range{Anchor: 6, Head: 6}, text.Range{Anchor: 1, Head: 1}},
		// a backward selection's Cursor() is Head itself
		{"backward selection", "abc\ndef", text.Range{Anchor: 6, Head: 4}, text.Range{Anchor: 0, Head: 0}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := text.New([]byte(c.content))
			require.Equal(t, c.want, Up(buf, c.r))
		})
	}
}
