package main

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
)

func pressAlt(a *App, r rune) {
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModAlt))
}

func starts(a *App) []int {
	var out []int
	for _, r := range a.sel.Ranges() {
		out = append(out, r.From())
	}
	return out
}

// 2C copies the cursor two lines down, same column.
func TestCopyCursorDown(t *testing.T) {
	a := &App{buf: text.New([]byte("abcd\nefgh\nijkl"))}
	typeKeys(a, "l2C")
	require.Equal(t, []int{1, 6, 11}, starts(a))
	require.Equal(t, 11, a.sel.Primary().From(), "the last copy is primary")
}

// Alt-C copies up.
func TestCopyCursorUp(t *testing.T) {
	a := &App{buf: text.New([]byte("abcd\nefgh\nijkl"))}
	typeKeys(a, "jjl")
	pressAlt(a, 'C')
	require.Equal(t, []int{6, 11}, starts(a))
}

// Typing in Insert goes to every cursor, and the offsets after each one
// shift by what the earlier ones added (ж is 2 bytes).
func TestInsertAtManyCursors(t *testing.T) {
	a := &App{buf: text.New([]byte("a\nb\nc"))}
	typeKeys(a, "2Ci")
	typeKeys(a, "ж")
	pressKey(a, tcell.KeyEsc)
	require.Equal(t, "жa\nжb\nжc", a.buf.String())
	require.Equal(t, []int{2, 6, 10}, starts(a))
}

// The whole multi-cursor edit is one undo step.
func TestManyCursorsOneUndoStep(t *testing.T) {
	a := &App{buf: text.New([]byte("a\nb\nc"))}
	typeKeys(a, "2CiXY")
	pressKey(a, tcell.KeyEsc)
	require.Equal(t, "XYa\nXYb\nXYc", a.buf.String())

	typeKeys(a, "u")
	require.Equal(t, "a\nb\nc", a.buf.String())
}

// Backspace cuts before every cursor.
func TestBackspaceAtManyCursors(t *testing.T) {
	a := &App{buf: text.New([]byte("ab\ncd\nef"))}
	typeKeys(a, "l2Ci")
	pressKey(a, tcell.KeyBackspace2)
	require.Equal(t, "b\nd\nf", a.buf.String())
}

// d, r and c act on every selection.
func TestVerbsOnManyCursors(t *testing.T) {
	a := &App{buf: text.New([]byte("abc\ndef\nghi"))}
	typeKeys(a, "2Cd")
	require.Equal(t, "bc\nef\nhi", a.buf.String())

	a = &App{buf: text.New([]byte("abc\ndef\nghi"))}
	typeKeys(a, "2CrZ")
	require.Equal(t, "Zbc\nZef\nZhi", a.buf.String())

	a = &App{buf: text.New([]byte("abc\ndef\nghi"))}
	typeKeys(a, "2CcX")
	pressKey(a, tcell.KeyEsc)
	require.Equal(t, "Xbc\nXef\nXhi", a.buf.String())
}

// Motions move every cursor; two that meet become one.
func TestMotionsOnManyCursors(t *testing.T) {
	a := &App{buf: text.New([]byte("abc\ndef"))}
	typeKeys(a, "Cl")
	require.Equal(t, []int{1, 5}, starts(a))
	typeKeys(a, "j")
	// the first cursor goes down to the 2nd line (5), the second has no
	// line below and stays: they land on one rune and merge
	require.Equal(t, []int{5}, starts(a))
}

// , keeps the primary only; Alt-, drops it; ( and ) rotate it.
func TestPrimaryKeys(t *testing.T) {
	a := &App{buf: text.New([]byte("a\nb\nc"))}
	typeKeys(a, "2C")
	require.Equal(t, 4, a.sel.Primary().From())

	typeKeys(a, "(")
	require.Equal(t, 2, a.sel.Primary().From())
	typeKeys(a, ")")
	require.Equal(t, 4, a.sel.Primary().From())

	pressAlt(a, ',')
	require.Equal(t, []int{0, 2}, starts(a))

	typeKeys(a, ",")
	require.Equal(t, 1, a.sel.Len())
}

// The last selection can't be dropped.
func TestRemoveLastPrimary(t *testing.T) {
	a := &App{buf: text.New([]byte("a"))}
	pressAlt(a, ',')
	require.Equal(t, 1, a.sel.Len())
	require.True(t, a.msg.err)
}

// % selects everything; s asks for a regex and keeps its matches, with
// the prompt label in the footer.
func TestSelectRegex(t *testing.T) {
	a := &App{buf: text.New([]byte("a1 b22 c3"))}
	typeKeys(a, "%s")
	require.Equal(t, mode.Command, a.mode)
	require.Equal(t, "select:", a.prompt.label)

	typeKeys(a, `\d+`)
	pressKey(a, tcell.KeyEnter)

	require.Equal(t, mode.Normal, a.mode)
	require.Empty(t, a.prompt.label, "back to plain ':' commands")
	require.Equal(t, []text.Range{{Anchor: 1, Head: 2}, {Anchor: 4, Head: 6}, {Anchor: 8, Head: 9}}, a.sel.Ranges())

	typeKeys(a, "d")
	require.Equal(t, "a b c", a.buf.String())
}

// No match: the selection stays and the footer says so. A bad regex too.
func TestSelectRegexNothing(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	typeKeys(a, "%szz")
	pressKey(a, tcell.KeyEnter)
	require.True(t, a.msg.err)
	require.Equal(t, text.Range{Anchor: 0, Head: 3}, a.sel.Primary())

	typeKeys(a, "s(")
	pressKey(a, tcell.KeyEnter)
	require.Contains(t, a.msg.text, "bad regex")
}

// Esc closes the prompt, and the next ':' is a plain command line again.
func TestPromptEsc(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	typeKeys(a, "sab")
	pressKey(a, tcell.KeyEsc)
	require.Equal(t, mode.Normal, a.mode)
	require.Empty(t, a.prompt.label)
	require.Empty(t, a.cmdline)

	typeKeys(a, ":")
	require.Empty(t, a.prompt.label)
}

// S splits at the regex; c on the pieces replaces each of them.
func TestSplitRegex(t *testing.T) {
	a := &App{buf: text.New([]byte("a,b,c"))}
	typeKeys(a, "%S,")
	pressKey(a, tcell.KeyEnter)
	require.Equal(t, 3, a.sel.Len())

	typeKeys(a, "cX")
	pressKey(a, tcell.KeyEsc)
	require.Equal(t, "X,X,X", a.buf.String())
}

// Alt-s: a selection per line; K and Alt-K filter by regex.
func TestSplitLinesAndKeep(t *testing.T) {
	a := &App{buf: text.New([]byte("foo\nbar\nbaz"))}
	typeKeys(a, "%")
	pressAlt(a, 's')
	require.Equal(t, []int{0, 4, 8}, starts(a))

	typeKeys(a, "Kba")
	pressKey(a, tcell.KeyEnter)
	require.Equal(t, []int{4, 8}, starts(a))

	pressAlt(a, 'K')
	typeKeys(a, "z")
	pressKey(a, tcell.KeyEnter)
	require.Equal(t, []int{4}, starts(a))
}

// Select mode extends every cursor.
func TestSelectModeManyCursors(t *testing.T) {
	a := &App{buf: text.New([]byte("abc\ndef"))}
	typeKeys(a, "Cvl")
	require.Equal(t, []text.Range{{Anchor: 0, Head: 2}, {Anchor: 4, Head: 6}}, a.sel.Ranges())
}
