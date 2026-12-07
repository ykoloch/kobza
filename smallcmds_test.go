package main

import (
	tcell "github.com/gdamore/tcell/v2"
	"github.com/ykoloch/kobza/internal/mode"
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
