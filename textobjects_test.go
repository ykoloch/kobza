package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
)

// mi( selects inside the parens, ma( with them; d then cuts it.
func TestMatchInsideAround(t *testing.T) {
	a := &App{buf: text.New([]byte("f(a, b) + g"))}
	typeKeys(a, "llmi(")
	require.Equal(t, text.Range{Anchor: 2, Head: 6}, a.sel.Primary())

	typeKeys(a, ";ma(")
	require.Equal(t, text.Range{Anchor: 1, Head: 7}, a.sel.Primary())

	typeKeys(a, "d")
	require.Equal(t, "f + g", a.buf.String())
}

// The closer, or any pair char, names the pair; quotes work; so does c
// on top of it: ci" is mi"c.
func TestMatchQuotes(t *testing.T) {
	a := &App{buf: text.New([]byte(`say "hi" now`))}
	typeKeys(a, `6lmi"cX`)
	require.Equal(t, `say "X" now`, a.buf.String())
}

// A count goes outward: 2mi( is the enclosing parens.
func TestMatchCount(t *testing.T) {
	a := &App{buf: text.New([]byte("a(b(c)d)e"))}
	typeKeys(a, "4l2mi(")
	require.Equal(t, text.Range{Anchor: 2, Head: 7}, a.sel.Primary())
}

// w, W and m as objects; every cursor gets its own.
func TestMatchWordsAndClosest(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar-baz"))}
	typeKeys(a, "5lmiw")
	require.Equal(t, text.Range{Anchor: 4, Head: 7}, a.sel.Primary())

	a = &App{buf: text.New([]byte("foo bar-baz"))}
	typeKeys(a, "5lmiW")
	require.Equal(t, text.Range{Anchor: 4, Head: 11}, a.sel.Primary())

	a = &App{buf: text.New([]byte("[a(b)c]"))}
	typeKeys(a, "3lmim")
	require.Equal(t, text.Range{Anchor: 3, Head: 4}, a.sel.Primary())

	// every cursor gets its own object
	a = &App{buf: text.New([]byte("(a)\n(b)"))}
	typeKeys(a, "lCmi(")
	require.Equal(t, []int{1, 5}, starts(a))
}

// Nothing there: the selection stays and the footer says so; the pending
// keys don't leak into the next one.
func TestMatchNothing(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	typeKeys(a, "mi(")
	require.True(t, a.msg.err)
	require.Equal(t, text.Range{}, a.sel.Primary())

	// an unknown key after m drops it; the next key is a plain command
	typeKeys(a, "mxl")
	require.Equal(t, text.Range{Anchor: 1, Head: 1}, a.sel.Primary())
}

// In Select mode the object replaces the selection and ends the mode.
func TestMatchLeavesSelect(t *testing.T) {
	a := &App{buf: text.New([]byte("(ab)"))}
	typeKeys(a, "lvmi(")
	require.Equal(t, mode.Normal, a.mode)
	require.Equal(t, text.Range{Anchor: 1, Head: 3}, a.sel.Primary())
}
