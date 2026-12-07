package main

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"
)

func prompt(a *App, keys string) {
	typeKeys(a, keys)
	pressKey(a, tcell.KeyEnter)
}

// | feeds each selection to the command and swaps it for the output.
func TestShellPipe(t *testing.T) {
	a := newText("abc def")
	typeKeys(a, "w")
	prompt(a, "|tr a-z A-Z")
	require.Equal(t, "ABC def", a.buf.String()) // "abc " -> "ABC "

	typeKeys(a, "u")
	require.Equal(t, "abc def", a.buf.String(), "one undo step")
}

// With several selections each one gets its own run.
func TestShellPipeMany(t *testing.T) {
	a := newText("ab cd")
	typeKeys(a, "%")
	prompt(a, "S ")            // split on the space: two selections
	prompt(a, "|sed 's/$/!/'") // each gets its own run
	require.Equal(t, "ab! cd!", a.buf.String())
}

// A failing command changes nothing and shows what it said.
func TestShellPipeFails(t *testing.T) {
	a := newText("abc")
	prompt(a, "|echo nope >&2; exit 1")
	require.Equal(t, "abc", a.buf.String())
	require.True(t, a.msg.err)
	require.Equal(t, "nope", a.msg.text)
}

// ! puts the output before the selection, A-! after it, minus the last
// line break; the output is selected.
func TestShellInsertAppend(t *testing.T) {
	a := newText("xy")
	prompt(a, "!echo 2024")
	require.Equal(t, "2024xy", a.buf.String())

	b := newText("xy")
	pressAlt(b, '!')
	prompt(b, "echo Z")
	require.Equal(t, "xZy", b.buf.String(), "after the rune under the cursor")
}

// $ keeps the selections the command succeeds on.
func TestShellKeep(t *testing.T) {
	a := newText("foo bar foo")
	typeKeys(a, "%")
	prompt(a, "sfoo")
	require.Equal(t, 2, a.sel.Len())
	// all of them succeed: nothing dropped
	prompt(a, "$grep -q foo")
	require.Equal(t, 2, a.sel.Len())
	prompt(a, "$grep -q zzz")
	require.True(t, a.msg.err, "none left: the selection stays")
	require.Equal(t, 2, a.sel.Len())
}
