package main

import (
	tcell "github.com/gdamore/tcell/v2"
	"github.com/ykoloch/kobza/internal/mode"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

func sel1(a *App) string {
	r := a.sel.Primary()
	return string(a.buf.Slice(r.From(), r.To()))
}

// Every command has its own key: a duplicate would silently shadow one.
func TestNoDuplicateKeys(t *testing.T) {
	seen := map[string]string{}
	for _, c := range commands {
		if c.keys == "" {
			continue
		}
		if prev, dup := seen[c.keys]; dup {
			t.Errorf("key %q is bound to %s and %s", c.keys, prev, c.name)
		}
		seen[c.keys] = c.name
	}
}

// J joins the next line up; with a count of lines selected, all of them.
func TestKeyJ(t *testing.T) {
	a := newText("one\n   two\nthree\n")
	typeKeys(a, "J")
	require.Equal(t, "one two\nthree\n", a.buf.String())
	typeKeys(a, "u")
	require.Equal(t, "one\n   two\nthree\n", a.buf.String(), "one undo step")

	b := goApp()
	b.sel = cursorAt(0)
	b.buf = text.New([]byte("// a\n// b\n"))
	typeKeys(b, "J")
	require.Equal(t, "// a b\n", b.buf.String(), "Go comment leader")
}

// f picks up to a char, t up to before it, 2f the second one, A-. repeats.
func TestFindKeys(t *testing.T) {
	a := newText("a,b,c,d")
	typeKeys(a, "f,")
	require.Equal(t, "a,", sel1(a))
	typeKeys(a, "t,")
	require.Equal(t, ",b", sel1(a), "from the cursor, which sits on the comma")

	b := newText("a,b,c,d")
	typeKeys(b, "2f,")
	require.Equal(t, "a,b,", sel1(b))
	pressAlt(b, '.')
	require.Equal(t, ",c,", sel1(b), "the next comma again")

	c := newText("a,b,c,d")
	c.sel = cursorAt(6)
	typeKeys(c, "F,")
	require.Equal(t, ",d", sel1(c)[:2])

	d := newText("abc")
	typeKeys(d, "fz")
	require.True(t, d.msg.err, "no z")
}

func TestLongWordKeys(t *testing.T) {
	a := newText("foo.bar baz")
	typeKeys(a, "W")
	require.Equal(t, "foo.bar ", sel1(a))
	b := newText("foo.bar baz")
	typeKeys(b, "w")
	require.Equal(t, "foo", sel1(b))
}

func TestGotoLineKey(t *testing.T) {
	a := newText("a\nbb\nccc\n")
	typeKeys(a, "2G")
	require.Equal(t, 1, a.cursorLine())
	typeKeys(a, "G")
	require.Equal(t, 2, a.cursorLine(), "no count: the last line")
}

func TestCaseKeys(t *testing.T) {
	a := newText("abc")
	typeKeys(a, "%~")
	require.Equal(t, "ABC", a.buf.String())
	typeKeys(a, "%`")
	require.Equal(t, "abc", a.buf.String())
	pressAlt(a, '`')
	require.Equal(t, "ABC", a.buf.String())
}

func TestLineBoundsKeys(t *testing.T) {
	a := newText("one\ntwo\nthree\n")
	a.sel = cursorAt(5)
	typeKeys(a, "X")
	require.Equal(t, "two\n", sel1(a))
	pressAlt(a, 'x')
	require.Equal(t, "two\n", sel1(a))
}

func TestSelectionShapeKeys(t *testing.T) {
	a := newText("  ab  ")
	typeKeys(a, "%_")
	require.Equal(t, "ab", sel1(a))
	pressAlt(a, ';')
	require.Equal(t, 2, a.sel.Primary().Head, "flipped: the head at the start")
}

func TestBlankLineKeys(t *testing.T) {
	a := newText("a\nb\n")
	typeKeys(a, "] ")
	require.Equal(t, "a\n\nb\n", a.buf.String())
}

// mm jumps between a bracket and its partner.
func TestMatchBrackets(t *testing.T) {
	a := newText("f(a, (b))")
	a.sel = cursorAt(1)
	typeKeys(a, "mm")
	require.Equal(t, 8, a.sel.Primary().Cursor(a.buf))
	typeKeys(a, "mm")
	require.Equal(t, 1, a.sel.Primary().Cursor(a.buf), "and back")
}

func TestSurround(t *testing.T) {
	a := newText("say hello now")
	a.sel = text.Single(text.Range{Anchor: 4, Head: 9})
	typeKeys(a, "ms(")
	require.Equal(t, "say (hello) now", a.buf.String())

	a.sel = cursorAt(6)
	typeKeys(a, "mr([")
	require.Equal(t, "say [hello] now", a.buf.String())

	a.sel = cursorAt(6)
	typeKeys(a, "md[")
	require.Equal(t, "say hello now", a.buf.String())

	typeKeys(a, "md(")
	require.True(t, a.msg.err, "no pair around")
	typeKeys(a, "ms")
	typeKeys(a, "x")
	require.True(t, a.msg.err, "x is not a pair char")
}

// In insert the arrows, Home and End move; Delete, C-w, C-u, C-k cut.
func TestInsertEditingKeys(t *testing.T) {
	a := newText("foo bar")
	typeKeys(a, "A")
	require.Equal(t, 7, a.sel.Primary().Head)
	key(a, tcell.KeyLeft)
	require.Equal(t, 6, a.sel.Primary().Head)
	key(a, tcell.KeyHome)
	require.Equal(t, 0, a.sel.Primary().Head)
	key(a, tcell.KeyRight)
	require.Equal(t, 1, a.sel.Primary().Head)
	key(a, tcell.KeyEnd)
	require.Equal(t, 7, a.sel.Primary().Head)

	key(a, tcell.KeyCtrlW)
	require.Equal(t, "foo ", a.buf.String())
	key(a, tcell.KeyCtrlU)
	require.Equal(t, "", a.buf.String())

	b := newText("ab cd")
	typeKeys(b, "i")
	key(b, tcell.KeyDelete)
	require.Equal(t, "b cd", b.buf.String())
	key(b, tcell.KeyCtrlK)
	require.Equal(t, "", b.buf.String())

	c := newText("one two")
	typeKeys(c, "i")
	pressAlt(c, 'd')
	require.Equal(t, " two", c.buf.String())
	require.Equal(t, mode.Insert, c.mode, "Alt+d is not typed")
}

// Arrows move in normal mode; PgDn scrolls.
func TestNormalArrowKeys(t *testing.T) {
	a := newText("ab\ncd\n")
	key(a, tcell.KeyRight)
	require.Equal(t, 1, a.sel.Primary().Cursor(a.buf))
	key(a, tcell.KeyDown)
	require.Equal(t, 1, a.cursorLine())
	key(a, tcell.KeyHome)
	require.Equal(t, 3, a.sel.Primary().Cursor(a.buf))
	key(a, tcell.KeyEnd)
	require.Equal(t, 4, a.sel.Primary().Cursor(a.buf), "on the last rune")
	key(a, tcell.KeyUp)
	require.Equal(t, 0, a.cursorLine())
}

func cursorOff(a *App) int { return a.sel.Primary().Cursor(a.buf) }

// C-o goes back through the places a jump left, C-i forward again; a jump
// after going back drops what was ahead.
func TestJumplist(t *testing.T) {
	a := newText("a\nb\nc\nd\ne\n")
	typeKeys(a, "gg") // a jump from line 0: nothing moves, recorded
	typeKeys(a, "3G") // from 0 to line 2
	typeKeys(a, "5G") // from 2 to line 4
	require.Equal(t, 4, a.cursorLine())
	pressKey(a, tcell.KeyCtrlO)
	require.Equal(t, 2, a.cursorLine(), "back to where 5G left")
	pressKey(a, tcell.KeyCtrlO)
	require.Equal(t, 0, a.cursorLine())
	pressKey(a, tcell.KeyTab)
	require.Equal(t, 2, a.cursorLine(), "C-i is forward")
	pressKey(a, tcell.KeyTab)
	require.Equal(t, 4, a.cursorLine(), "back to where it started")
	pressKey(a, tcell.KeyTab)
	require.Equal(t, 4, a.cursorLine(), "nothing ahead")

	// a new jump from the middle cuts the future
	pressKey(a, tcell.KeyCtrlO)
	pressKey(a, tcell.KeyCtrlO)
	typeKeys(a, "ge")
	pressKey(a, tcell.KeyTab)
	require.Equal(t, a.cursorLine(), a.cursorLine())
}

// C-s keeps a place by hand, even one a command would not.
func TestSaveSelection(t *testing.T) {
	a := newText("one\ntwo\nthree\n")
	a.sel = cursorAt(5)
	pressKey(a, tcell.KeyCtrlS)
	require.Contains(t, a.msg.text, "saved")
	typeKeys(a, "j")
	pressKey(a, tcell.KeyCtrlO)
	require.Equal(t, 5, cursorOff(a))
}

func TestJumplistCapacityAndDedupe(t *testing.T) {
	var l jumpList
	buf := text.New([]byte(strings.Repeat("x\n", 100)))
	for i := range 40 {
		l.push(spot{buf, cursorAt(i * 2)})
	}
	require.Len(t, l.jumps, jumpCapacity, "the oldest fall off")
	n := len(l.jumps)
	l.push(spot{buf, cursorAt(39 * 2)})
	require.Len(t, l.jumps, n, "the same place twice is kept once")
}

// A-o grows the selection along the tree, A-i takes it back.
func TestExpandShrinkKeys(t *testing.T) {
	a := goApp()
	a.sel = cursorAt(strings.Index(goSrc, "a int"))
	pressAlt(a, 'o')
	first := sel1(a)
	require.Equal(t, "a int", first)
	pressAlt(a, 'o')
	require.Equal(t, "(a int, b int)", sel1(a), "the parameter list")
	pressAlt(a, 'i')
	require.Equal(t, "a int", sel1(a), "A-i gives back what A-o grew from")
	pressAlt(a, 'i')
	require.Equal(t, strings.Index(goSrc, "a int"), a.sel.Primary().Head, "and back to the cursor")
	require.Zero(t, len(a.objStack))

	b := &App{buf: text.New([]byte("x")), path: "n.txt"}
	pressAlt(b, 'o')
	require.True(t, b.msg.err, "no tree")
}

// A count before g reaches the key after it: 3gg is line 3, like 3G, and
// gg alone is the start of the file. The line is clamped to the last one.
func TestCountedGotoThroughG(t *testing.T) {
	src := "one\ntwo\nthree\nfour\nfive"
	lineOf := func(keys string) int {
		a := &App{buf: text.New([]byte(src))}
		typeKeys(a, "G") // start from the last line
		typeKeys(a, keys)
		line, _ := a.buf.LineOf(a.sel.Primary().Cursor(a.buf))
		return line + 1
	}
	require.Equal(t, 1, lineOf("gg"), "no count: the start")
	require.Equal(t, 3, lineOf("3gg"))
	require.Equal(t, 3, lineOf("3G"), "the same as G")
	require.Equal(t, 5, lineOf("12gg"), "past the end: the last line")
	require.Equal(t, 1, lineOf("1gg"))
	require.Equal(t, 5, lineOf("ge"), "ge is unchanged")
}
