package main

import (
	"fmt"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
)

// typeKeys feeds runes to handleKey one by one, as the event loop would.
func typeKeys(a *App, keys string) {
	for _, r := range keys {
		a.handleKey(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
}

// Digits build the count: 1-9 start it, any digit continues it
// (count*10 + digit), a lone '0' doesn't start one.
func TestCount(t *testing.T) {
	cases := []struct {
		name string
		keys string
		want int
	}{
		{"nothing typed", "", 0},
		{"one digit", "3", 3},
		// 12, not 13: next replaces the count, it isn't added to it
		{"two digits", "12", 12},
		{"zero continues", "10", 10},
		{"zeros continue", "100", 100},
		{"lone zero starts nothing", "0", 0},
		{"leading zero is not part of it", "05", 5},
		// 9 nines would be 999_999_999 > maxCount: the 9th digit is dropped
		{"capped", "999999999", 99_999_999},
		{"at the cap", "100000000", maxCount},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := &App{buf: text.New([]byte("foo bar"))}
			typeKeys(a, c.keys)
			require.Equal(t, c.want, a.count)
		})
	}
}

// A digit is eaten by the count: it never reaches the key switch, so the
// selection stays where it was.
func TestCountDoesNotMove(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "3")
	require.Equal(t, text.Range{}, a.sel.Primary())
}

// The cap blocks digits only: other keys still work at the cap, : opens
// the command line.
func TestCountCapKeepsKeys(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "100000000:")
	require.Equal(t, mode.Command, a.mode)
}

// Motions take the count: words span the whole way, navigation repeats.
// Without a count every motion is a single step.
func TestCountedMotions(t *testing.T) {
	sel := func(anchor, head int) text.Range { return text.Range{Anchor: anchor, Head: head} }

	cases := []struct {
		name    string
		content string
		start   int
		keys    string
		want    text.Range
	}{
		{"w without a count", "foo bar baz qux", 0, "w", sel(0, 4)},
		{"3w selects three words", "foo bar baz qux", 0, "3w", sel(0, 12)},
		{"3e", "foo bar baz qux", 0, "3e", sel(0, 11)},
		{"3b from the end", "foo bar baz qux", 15, "3b", sel(15, 4)},
		{"3l moves three runes", "abcdef", 0, "3l", sel(3, 3)},
		{"l without a count", "abcdef", 0, "l", sel(1, 1)},
		// a two-digit count: 12 steps, not 1 and then 2
		{"12l", "abcdefghijklmnop", 0, "12l", sel(12, 12)},
		// the count is gone after one motion: the second w is a single step
		{"count lives for one motion", "foo bar baz qux", 0, "2ww", sel(8, 12)},
		// an unbound key eats the count too: w after it is a single step
		{"unbound key drops the count", "foo bar baz qux", 0, "3Zw", sel(0, 4)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := &App{buf: text.New([]byte(c.content)), sel: text.Single(sel(c.start, c.start))}
			typeKeys(a, c.keys)
			sel := a.sel.Primary()
			sel.GoalCol, sel.HasGoal = 0, false
			require.Equal(t, c.want, sel)
		})
	}
}

// 2j: Down twice, the goal column carried across both steps.
func TestCountedDown(t *testing.T) {
	a := &App{buf: text.New([]byte("abc\nx\nabc"))}
	a.sel = text.Single(text.Range{Anchor: 2, Head: 2})
	typeKeys(a, "2j")
	require.Equal(t, text.Range{Anchor: 8, Head: 8, GoalCol: 2, HasGoal: true}, a.sel.Primary())
}

// pressKey feeds one special key (Esc, Enter...) to handleKey.
func pressKey(a *App, k tcell.Key) {
	a.handleKey(tcell.NewEventKey(k, 0, tcell.ModNone))
}

// i enters insert mode with the selection collapsed to its start: typing
// goes in before what was selected. Esc brings back normal mode.
func TestInsertMode(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	require.Equal(t, mode.Normal, a.mode, "starts in normal")

	// w selects "foo " [0,4); i collapses it to 0
	typeKeys(a, "wi")
	require.Equal(t, mode.Insert, a.mode)
	require.Equal(t, text.Range{Anchor: 0, Head: 0}, a.sel.Primary())

	pressKey(a, tcell.KeyEscape)
	require.Equal(t, mode.Normal, a.mode)
}

// Esc is one rule: back to a clean normal. In normal mode it drops the
// pending count, but it is not a deselect: the selection stays (; does that).
func TestEscInNormal(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "w3")
	sel := a.sel.Primary()

	pressKey(a, tcell.KeyEscape)
	require.Equal(t, mode.Normal, a.mode)
	require.Zero(t, a.count, "count dropped")
	require.Equal(t, sel, a.sel.Primary(), "selection kept")
}

// In insert mode a rune is text, not a command: d, w, q and digits all
// land in the buffer, each right after the one before.
func TestTypeInInsert(t *testing.T) {
	a := &App{buf: text.New([]byte("ab"))}
	a.sel = text.Single(text.Range{Anchor: 1, Head: 1})

	// i keeps the empty cursor at 1, between a and b
	typeKeys(a, "idwq3п")
	require.Equal(t, "adwq3пb", a.buf.String())
	// п is 2 bytes: the cursor stands on b at 7, not 6
	require.Equal(t, text.Range{Anchor: 7, Head: 7}, a.sel.Primary())
	require.Equal(t, mode.Insert, a.mode, "still inserting")
	require.Zero(t, a.count, "3 is text, not a count")

	// after Esc the same keys are commands again: d deletes b
	pressKey(a, tcell.KeyEscape)
	typeKeys(a, "d")
	require.Equal(t, "adwq3п", a.buf.String())
}

// tcell gives control keys a printable Rune(): Ctrl+D is 'd', Tab is 'i',
// Enter is 'm'. Only a KeyRune is a command; the rest are not letters.
func TestSpecialKeysAreNotCommands(t *testing.T) {
	a := &App{buf: text.New([]byte("ab"))}
	keys := []rune{0x04, 0x11, '\t', '\r'} // Ctrl+D, Ctrl+Q, Tab, Enter
	for _, ch := range keys {
		quit := a.handleKey(tcell.NewEventKey(tcell.KeyRune, ch, tcell.ModNone))
		require.False(t, quit, "%#x quit", ch)
	}
	require.Equal(t, "ab", a.buf.String(), "nothing deleted")
	require.Equal(t, mode.Normal, a.mode, "Tab didn't enter insert")
}

// In insert Enter and Tab are text too: "\n" splits the line, "\t" goes in
// as is. Both leave the cursor right after what they put in.
func TestEnterTabInInsert(t *testing.T) {
	a := &App{buf: text.New([]byte("ab"))}
	a.sel = text.Single(text.Range{Anchor: 1, Head: 1})

	typeKeys(a, "i")
	pressKey(a, tcell.KeyEnter)
	require.Equal(t, "a\nb", a.buf.String())
	require.Equal(t, text.Range{Anchor: 2, Head: 2}, a.sel.Primary(), "start of the new line")

	pressKey(a, tcell.KeyTab)
	require.Equal(t, "a\n\tb", a.buf.String())
	require.Equal(t, text.Range{Anchor: 3, Head: 3}, a.sel.Primary())
	require.Equal(t, mode.Insert, a.mode)
}

// Backspace in insert deletes the rune before the cursor; terminals send
// it as either KeyBackspace (^H) or KeyBackspace2 (DEL), so both work.
func TestBackspaceInInsert(t *testing.T) {
	for _, k := range []tcell.Key{tcell.KeyBackspace, tcell.KeyBackspace2} {
		a := &App{buf: text.New([]byte("aпb"))}
		a.sel = text.Single(text.Range{Anchor: 3, Head: 3})

		typeKeys(a, "i")
		pressKey(a, k)
		require.Equal(t, "ab", a.buf.String(), "key %v", k)
		require.Equal(t, text.Range{Anchor: 1, Head: 1}, a.sel.Primary(), "key %v", k)
	}
}

// a appends after the selection: it collapses to its end, To. An empty
// cursor steps past the rune under its block, but never past '\n' (typing
// would land on the next line) nor past the end of the buffer.
func TestAppend(t *testing.T) {
	cases := []struct {
		name    string
		content string
		sel     text.Range
		want    int
	}{
		// "w" made [0,4) "foo ": typing goes before "bar"
		{"selection", "foo bar", text.Range{Anchor: 0, Head: 4}, 4},
		{"backward selection", "foo bar", text.Range{Anchor: 4, Head: 0}, 4},
		{"empty cursor", "abc", text.Range{Anchor: 1, Head: 1}, 2},
		// "п" is 2 bytes: past all of it
		{"cyrillic under the block", "пр", text.Range{Anchor: 0, Head: 0}, 2},
		{"on newline", "a\nb", text.Range{Anchor: 1, Head: 1}, 1},
		{"end of buffer", "ab", text.Range{Anchor: 2, Head: 2}, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := &App{buf: text.New([]byte(c.content))}
			a.sel = text.Single(c.sel)
			typeKeys(a, "a")
			require.Equal(t, mode.Insert, a.mode)
			require.Equal(t, text.Range{Anchor: c.want, Head: c.want}, a.sel.Primary())
		})
	}
}

// A appends at the end of the cursor's line: right before its '\n', or at
// the end of the buffer on the last line. The line is the block cursor's,
// so a selection reaching into the next line appends there.
func TestAppendLineEnd(t *testing.T) {
	cases := []struct {
		name    string
		content string
		sel     text.Range
		want    int
	}{
		{"line start", "ab\ncd", text.Range{Anchor: 0, Head: 0}, 2},
		{"already on '\\n'", "ab\ncd", text.Range{Anchor: 2, Head: 2}, 2},
		{"last line ends the buffer", "ab\ncd", text.Range{Anchor: 3, Head: 3}, 5},
		// the end is in bytes: "пр" is 4 of them
		{"cyrillic line", "пр\nx", text.Range{Anchor: 0, Head: 0}, 4},
		{"empty line", "a\n\nb", text.Range{Anchor: 2, Head: 2}, 2},
		{"empty buffer", "", text.Range{Anchor: 0, Head: 0}, 0},
		// [0,4) ends on "c": the block cursor is on line 1
		{"selection into the next line", "ab\ncd", text.Range{Anchor: 0, Head: 4}, 5},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := &App{buf: text.New([]byte(c.content))}
			a.sel = text.Single(c.sel)
			typeKeys(a, "A")
			require.Equal(t, mode.Insert, a.mode)
			require.Equal(t, text.Range{Anchor: c.want, Head: c.want}, a.sel.Primary())
		})
	}
}

// g starts a two-key command: the key after it is read in g's own table,
// whatever it means alone. An unknown second key cancels quietly, and so
// does Esc; either way the key after that is a plain command again.
func TestGotoPrefix(t *testing.T) {
	cases := []struct {
		name string
		keys string
		esc  bool // press Esc after keys, then "l"
		want text.Range
		buf  string
	}{
		{"gl selects to the line end", "gl", false, text.Range{Anchor: 0, Head: 3}, "abc\nd"},
		// d after g is not delete: g's table has no d
		{"unknown second key cancels", "gdl", false, text.Range{Anchor: 1, Head: 1}, "abc\nd"},
		// 3 after g is not a count either: l moves by one
		{"digit after g cancels", "g3l", false, text.Range{Anchor: 1, Head: 1}, "abc\nd"},
		// l after Esc is a plain l, not gl
		{"Esc cancels", "g", true, text.Range{Anchor: 1, Head: 1}, "abc\nd"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := &App{buf: text.New([]byte("abc\nd"))}
			typeKeys(a, c.keys)
			if c.esc {
				pressKey(a, tcell.KeyEscape)
				typeKeys(a, "l")
			}
			require.Equal(t, c.want, a.sel.Primary())
			require.Equal(t, c.buf, a.buf.String(), "buffer untouched")
			require.Equal(t, mode.Normal, a.mode)
		})
	}
}

// In insert g is just a letter.
func TestGInInsert(t *testing.T) {
	a := &App{buf: text.New([]byte("ab"))}
	typeKeys(a, "igl")
	require.Equal(t, "glab", a.buf.String())
}

// gh and gs go back along the line: to its start, to its first non-blank.
func TestGotoLineStart(t *testing.T) {
	a := &App{buf: text.New([]byte("  abc"))}
	a.sel = text.Single(text.Range{Anchor: 4, Head: 4})
	typeKeys(a, "gh")
	require.Equal(t, text.Range{Anchor: 4, Head: 0}, a.sel.Primary(), "gh")

	a.sel = text.Single(text.Range{Anchor: 4, Head: 4})
	typeKeys(a, "gs")
	require.Equal(t, text.Range{Anchor: 4, Head: 2}, a.sel.Primary(), "gs")
}

// I inserts at the line's first non-blank: gs, then i collapses to From.
// A blank line takes the cursor past its indent.
func TestInsertLineStart(t *testing.T) {
	cases := []struct {
		name    string
		content string
		sel     text.Range
		want    int
	}{
		{"from after the indent", "  abc", text.Range{Anchor: 4, Head: 4}, 2},
		{"from inside the indent", "  abc", text.Range{Anchor: 0, Head: 0}, 2},
		{"no indent", "abc", text.Range{Anchor: 2, Head: 2}, 0},
		{"blank line", "   \nx", text.Range{Anchor: 0, Head: 0}, 3},
		{"empty buffer", "", text.Range{Anchor: 0, Head: 0}, 0},
		// [0,6) ends on "c": the block's line is line 1, its "c" is at 5
		{"selection into the next line", "ab\n  cd", text.Range{Anchor: 0, Head: 6}, 5},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := &App{buf: text.New([]byte(c.content))}
			a.sel = text.Single(c.sel)
			typeKeys(a, "I")
			require.Equal(t, mode.Insert, a.mode)
			require.Equal(t, text.Range{Anchor: c.want, Head: c.want}, a.sel.Primary())
		})
	}
}

// gg and ge jump to the first and the last line, selecting nothing.
func TestGotoFileEnds(t *testing.T) {
	a := &App{buf: text.New([]byte("ab\ncd\nef\n"))}
	a.sel = text.Single(text.Range{Anchor: 4, Head: 4})
	typeKeys(a, "gg")
	require.Equal(t, text.Range{}, a.sel.Primary(), "gg")

	typeKeys(a, "ge")
	require.Equal(t, text.Range{Anchor: 6, Head: 6}, a.sel.Primary(), "ge")
}

// o and O open a line below or above and enter insert on it.
func TestOpenLine(t *testing.T) {
	a := &App{buf: text.New([]byte("ab\ncd"))}
	typeKeys(a, "ox")
	require.Equal(t, "ab\nx\ncd", a.buf.String(), "o")
	require.Equal(t, mode.Insert, a.mode)

	a = &App{buf: text.New([]byte("ab\ncd"))}
	a.sel = text.Single(text.Range{Anchor: 4, Head: 4})
	typeKeys(a, "Ox")
	require.Equal(t, "ab\nx\ncd", a.buf.String(), "O")
	require.Equal(t, mode.Insert, a.mode)
}

// cursorLine is the line the block cursor is on.
func cursorLine(a *App) int {
	line, _ := a.buf.LineOf(a.sel.Primary().Cursor(a.buf))
	return line
}

// Ctrl+D and Ctrl+U scroll half the text area, and the cursor goes along:
// it keeps its row on screen, like Vim. The view stops once the last line
// is at the bottom; the cursor keeps going down to it.
func TestHalfPage(t *testing.T) {
	var lines []byte
	for n := range 20 {
		lines = fmt.Appendf(lines, "%d\n", n)
	}
	a := &App{buf: text.New(lines[:len(lines)-1]), height: 10}

	steps := []struct {
		key       tcell.Key
		top, line int
	}{
		{tcell.KeyCtrlD, 5, 5},
		{tcell.KeyCtrlD, 10, 10},
		// 20 lines in 10 rows: top stops at 10, the cursor doesn't
		{tcell.KeyCtrlD, 10, 15},
		{tcell.KeyCtrlD, 10, 19},
		{tcell.KeyCtrlU, 5, 14},
		{tcell.KeyCtrlU, 0, 9},
		// at the top the view stays, the cursor still goes up
		{tcell.KeyCtrlU, 0, 4},
		{tcell.KeyCtrlU, 0, 0},
	}
	for i, s := range steps {
		pressKey(a, s.key)
		require.Equal(t, s.top, a.top, "step %d top", i)
		require.Equal(t, s.line, cursorLine(a), "step %d cursor line", i)
	}
}

// Ctrl+D is a whole command: it drops a pending prefix and the count.
func TestHalfPageDropsPending(t *testing.T) {
	a := &App{buf: text.New([]byte("ab\ncd\nef")), height: 2}
	typeKeys(a, "3g")
	pressKey(a, tcell.KeyCtrlD)
	require.Zero(t, a.pending, "pending")
	require.Zero(t, a.count, "count")
}

// In insert Ctrl+D cuts the next rune, as in Helix, and doesn't scroll.
func TestHalfPageNotInInsert(t *testing.T) {
	a := &App{buf: text.New([]byte("a\nb\nc\nd")), height: 2}
	typeKeys(a, "i")
	pressKey(a, tcell.KeyCtrlD)
	require.Zero(t, a.top)
	require.Equal(t, text.Range{}, a.sel.Primary())
	require.Equal(t, "\nb\nc\nd", a.buf.String())
}

// A whole Insert session is one undo step, and u/U walk it back and forth
// with the selection it started from.
func TestUndoInsertSession(t *testing.T) {
	a := &App{buf: text.New([]byte("ab"))}
	typeKeys(a, "ixyz")
	pressKey(a, tcell.KeyEsc)
	require.Equal(t, "xyzab", a.buf.String())

	typeKeys(a, "u")
	require.Equal(t, "ab", a.buf.String())
	require.Equal(t, text.Range{}, a.sel.Primary())

	typeKeys(a, "U")
	require.Equal(t, "xyzab", a.buf.String())
}

// Entering insert and leaving without typing leaves no step to undo.
func TestUndoEmptyInsert(t *testing.T) {
	a := &App{buf: text.New([]byte("ab"))}
	typeKeys(a, "d")
	typeKeys(a, "i")
	pressKey(a, tcell.KeyEsc)

	typeKeys(a, "u")
	require.Equal(t, "ab", a.buf.String())
}

// Two Insert sessions are two steps; d is its own step; o undoes in one go.
func TestUndoSteps(t *testing.T) {
	a := &App{buf: text.New([]byte("ab"))}
	typeKeys(a, "ix")
	pressKey(a, tcell.KeyEsc)
	typeKeys(a, "iy")
	pressKey(a, tcell.KeyEsc)
	typeKeys(a, "u")
	require.Equal(t, "xab", a.buf.String())

	typeKeys(a, "o")
	pressKey(a, tcell.KeyEsc)
	typeKeys(a, "u")
	require.Equal(t, "xab", a.buf.String())
}

// A fresh edit after undo drops the redo future.
func TestUndoThenEditDropsRedo(t *testing.T) {
	a := &App{buf: text.New([]byte("ab"))}
	typeKeys(a, "ix")
	pressKey(a, tcell.KeyEsc)
	typeKeys(a, "u")
	typeKeys(a, "iy")
	pressKey(a, tcell.KeyEsc)
	typeKeys(a, "U")
	require.Equal(t, "yab", a.buf.String())
}

// c cuts the selection and starts typing in its place; 2w selects two
// words, so c replaces both.
func TestChange(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar baz"))}
	typeKeys(a, "2wcX")
	require.Equal(t, mode.Insert, a.mode)
	require.Equal(t, "Xbaz", a.buf.String())
}

// With nothing selected c replaces the rune under the cursor, like d.
func TestChangeUnderCursor(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	typeKeys(a, "cX")
	require.Equal(t, "Xbc", a.buf.String())
}

// The cut and what was typed after it undo together, in one step.
func TestChangeIsOneUndoStep(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "wcXY")
	pressKey(a, tcell.KeyEsc)
	require.Equal(t, "XYbar", a.buf.String())

	typeKeys(a, "u")
	require.Equal(t, "foo bar", a.buf.String())
	// the selection c cut comes back with the text
	require.Equal(t, text.Range{Anchor: 0, Head: 4}, a.sel.Primary())
}

// r waits for one key and swaps the whole selection for it; the mode and
// the selection stay.
func TestReplaceKey(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "wrX")
	require.Equal(t, "XXXXbar", a.buf.String())
	require.Equal(t, mode.Normal, a.mode)
	require.Equal(t, text.Range{Anchor: 0, Head: 4}, a.sel.Primary())
}

// Enter and Tab are valid replacements; Esc cancels and the pending 'r'
// doesn't leak into the next key.
func TestReplaceSpecialKeys(t *testing.T) {
	a := &App{buf: text.New([]byte("ab"))}
	typeKeys(a, "r")
	pressKey(a, tcell.KeyTab)
	require.Equal(t, "\tb", a.buf.String())

	typeKeys(a, "r")
	pressKey(a, tcell.KeyEsc)
	require.Equal(t, "\tb", a.buf.String())
	typeKeys(a, "l")
	require.Equal(t, "\tb", a.buf.String())
}

func TestReplaceUndo(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "wrX")
	typeKeys(a, "u")
	require.Equal(t, "foo bar", a.buf.String())
}

// At EOF there is nothing to replace, and no empty undo step is left.
func TestReplaceAtEOFNoStep(t *testing.T) {
	a := &App{buf: text.New([]byte("a"))}
	typeKeys(a, "rX")
	typeKeys(a, "l")
	typeKeys(a, "rY")
	typeKeys(a, "u")
	require.Equal(t, "a", a.buf.String())
}

// v enters Select, v or Esc leaves it; the selection survives both.
func TestSelectToggle(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "v")
	require.Equal(t, mode.Select, a.mode)
	typeKeys(a, "v")
	require.Equal(t, mode.Normal, a.mode)

	typeKeys(a, "vl")
	pressKey(a, tcell.KeyEsc)
	require.Equal(t, mode.Normal, a.mode)
	require.Equal(t, text.Range{Anchor: 0, Head: 2}, a.sel.Primary())
}

// In Select the anchor stays and l, h grow and shrink the selection from it.
func TestSelectExtends(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "vll")
	require.Equal(t, text.Range{Anchor: 0, Head: 3}, a.sel.Primary())
	typeKeys(a, "h")
	require.Equal(t, text.Range{Anchor: 0, Head: 2}, a.sel.Primary())
}

// Over the anchor the selection turns around and keeps the anchor's rune.
func TestSelectTurnsAround(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "lvh")
	require.Equal(t, text.Range{Anchor: 2, Head: 0}, a.sel.Primary())
	// back over the anchor: it steps back, and the rune the cursor started
	// on (1) stays selected: [1,3)
	typeKeys(a, "ll")
	require.Equal(t, text.Range{Anchor: 1, Head: 3}, a.sel.Primary())
}

// A word motion extends across words, counts too: v2w from the start.
func TestSelectWords(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar baz"))}
	typeKeys(a, "vw")
	require.Equal(t, text.Range{Anchor: 0, Head: 4}, a.sel.Primary())
	typeKeys(a, "w")
	require.Equal(t, text.Range{Anchor: 0, Head: 8}, a.sel.Primary())
}

// j extends down by lines and keeps the goal column.
func TestSelectDown(t *testing.T) {
	a := &App{buf: text.New([]byte("abc\nd\nefg"))}
	typeKeys(a, "llvjj")
	// column 2 survives the short middle line: the cursor lands on 'g'
	require.Equal(t, text.Range{Anchor: 2, Head: 9, GoalCol: 2, HasGoal: true}, a.sel.Primary())
}

// d, c and r act on the selection, then Select ends (c goes on to Insert).
func TestSelectVerbsLeave(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "vlld")
	require.Equal(t, "bar", a.buf.String()[1:])
	require.Equal(t, mode.Normal, a.mode)

	a = &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "vllrX")
	require.Equal(t, "XXX bar", a.buf.String())
	require.Equal(t, mode.Normal, a.mode)

	a = &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "vllc")
	require.Equal(t, mode.Insert, a.mode)
}

// ; collapses the selection and stays in Select.
func TestSelectCollapse(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "vll;")
	require.Equal(t, mode.Select, a.mode)
	require.Equal(t, text.Range{Anchor: 2, Head: 2}, a.sel.Primary())
}

// Entering at the very end steps the anchor back, so one rune is selected.
func TestSelectAtEOF(t *testing.T) {
	a := &App{buf: text.New([]byte("ab"))}
	a.sel = text.Single(text.Range{Anchor: 2, Head: 2})
	typeKeys(a, "v")
	require.Equal(t, text.Range{Anchor: 1, Head: 2}, a.sel.Primary())
}

// An undo step per verb still holds from Select.
func TestSelectDeleteUndo(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "vlldu")
	require.Equal(t, "foo bar", a.buf.String())
}

// > and < shift the cursor's line by the language's indent unit: a tab in
// Go, two spaces in C; a count repeats it.
func TestIndentKeys(t *testing.T) {
	a := &App{buf: text.New([]byte("x\n")), path: "m.go"}
	typeKeys(a, ">")
	require.Equal(t, "\tx\n", a.buf.String())
	typeKeys(a, "<")
	require.Equal(t, "x\n", a.buf.String())
	typeKeys(a, "u")
	require.Equal(t, "\tx\n", a.buf.String(), "one undo step")

	c := &App{buf: text.New([]byte("y\n")), path: "m.c"}
	typeKeys(c, "2>")
	require.Equal(t, "    y\n", c.buf.String())
}

// space c and Ctrl+C comment the line in the language's own style, in one
// undo step; space C wraps in a block comment; a language with only block
// comments wraps on space c.
func TestCommentKeys(t *testing.T) {
	a := &App{buf: text.New([]byte("x := 1\n")), path: "m.go"}
	typeKeys(a, " c")
	require.Equal(t, "// x := 1\n", a.buf.String())
	pressKey(a, tcell.KeyCtrlC)
	require.Equal(t, "x := 1\n", a.buf.String())
	typeKeys(a, "u")
	require.Equal(t, "// x := 1\n", a.buf.String())

	p := &App{buf: text.New([]byte("x = 1\n")), path: "m.py"}
	typeKeys(p, " c")
	require.Equal(t, "# x = 1\n", p.buf.String())
	typeKeys(p, " C")
	require.True(t, p.msg.err, "python has no block comment")

	h := &App{buf: text.New([]byte("<p>\n")), path: "i.html"}
	typeKeys(h, " c")
	require.Equal(t, "<!-- <p> -->\n", h.buf.String())
}

// Brackets and quotes come in pairs in insert; Backspace between them
// takes both; auto-pairs = false turns it off.
func TestInsertAutoPairs(t *testing.T) {
	a := newText("")
	typeKeys(a, "i(")
	require.Equal(t, "()", a.buf.String())
	typeKeys(a, ")")
	require.Equal(t, "()", a.buf.String())
	require.Equal(t, 2, a.sel.Primary().Head)

	b := newText("")
	typeKeys(b, "i{")
	key(b, tcell.KeyBackspace2)
	require.Equal(t, "", b.buf.String())

	c := newText("")
	c.cfg.Editor.AutoPairsRaw = false
	typeKeys(c, "i(")
	require.Equal(t, "(", c.buf.String())
}

// Enter between a typed pair opens it onto three lines, the cursor
// indented on the middle one; in Go the unit is a tab.
func TestEnterBetweenBraces(t *testing.T) {
	a := &App{buf: text.New(nil), path: "x.go"}
	typeKeys(a, "ifunc f() {")
	key(a, tcell.KeyEnter)
	require.Equal(t, "func f() {\n\t\n}", a.buf.String())
	typeKeys(a, "x")
	require.Equal(t, "func f() {\n\tx\n}", a.buf.String())
}

// Typing Go: Enter after a brace or a case label indents, a closing brace
// on its own line steps back, and "o" on a line that opens a block indents.
func TestAutoIndentTypingGo(t *testing.T) {
	a := &App{buf: text.New(nil), path: "x.go"}
	typeKeys(a, "ifunc f() {")
	key(a, tcell.KeyEnter)
	typeKeys(a, "if x {")
	key(a, tcell.KeyEnter)
	typeKeys(a, "y")
	require.Contains(t, a.buf.String(), "func f() {\n\tif x {\n\t\ty\n\t}\n}")

	b := &App{buf: text.New([]byte("\tif x {\n}\n")), path: "x.go"}
	typeKeys(b, "o")
	require.Equal(t, "\tif x {\n\t\t\n}\n", b.buf.String())
}
