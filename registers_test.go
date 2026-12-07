package main

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
)

type fakeClip struct{ text string }

func (f *fakeClip) Set(s string) error   { f.text = s; return nil }
func (f *fakeClip) Get() (string, error) { return f.text, nil }

// y copies the selection, p pastes after it and selects the pasted text.
func TestYankPaste(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "wyp")
	// w selects "foo ", p puts it after
	require.Equal(t, "foo foo bar", a.buf.String())
	require.Equal(t, text.Range{Anchor: 4, Head: 8}, a.sel.Primary())
}

// P pastes before; a count repeats the text.
func TestPasteBeforeAndCount(t *testing.T) {
	a := &App{buf: text.New([]byte("ab"))}
	typeKeys(a, "yl")
	typeKeys(a, "P")
	require.Equal(t, "aab", a.buf.String())

	a = &App{buf: text.New([]byte("ab"))}
	typeKeys(a, "y3p")
	require.Equal(t, "aaaab", a.buf.String())
}

// d copies what it cuts, so d then p moves text; Alt-d doesn't copy.
func TestDeleteYanks(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	typeKeys(a, "dp")
	require.Equal(t, "bac", a.buf.String())

	// y copies "a"; Alt-d cuts "b" without copying it, so p brings back "a"
	a = &App{buf: text.New([]byte("abc"))}
	typeKeys(a, "yl")
	pressAlt(a, 'd')
	typeKeys(a, "p")
	require.Equal(t, "aca", a.buf.String())
}

// c copies what it cuts too.
func TestChangeYanks(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	typeKeys(a, "cX")
	pressKey(a, tcell.KeyEsc)
	typeKeys(a, "p")
	// the cursor sits after X, on 'b'; the register holds the cut "a"
	require.Equal(t, "Xbac", a.buf.String())
}

// Every selection is yanked and pasted into its own place; with fewer
// values the last is reused.
func TestPasteManySelections(t *testing.T) {
	a := &App{buf: text.New([]byte("ab\ncd\nef"))}
	typeKeys(a, "2Cy")
	require.Equal(t, 3, a.sel.Len())
	// y copied "a", "c", "e"; move each cursor right and paste after it
	typeKeys(a, "lp")
	require.Equal(t, "aba\ncdc\nefe", a.buf.String())

	// one value for three selections: the last one is reused
	a = &App{buf: text.New([]byte("ab\ncd\nef"))}
	_ = a.regs.Write('"', []string{"X"})
	typeKeys(a, "2Cp")
	require.Equal(t, "aXb\ncXd\neXf", a.buf.String())
}

// Lines yanked with their break paste as whole lines.
func TestLinewisePaste(t *testing.T) {
	a := &App{buf: text.New([]byte("one\ntwo\n"))}
	_ = a.regs.Write('"', []string{"new\n"})
	typeKeys(a, "p")
	require.Equal(t, "one\nnew\ntwo\n", a.buf.String())

	a = &App{buf: text.New([]byte("one\ntwo\n"))}
	_ = a.regs.Write('"', []string{"new\n"})
	typeKeys(a, "P")
	require.Equal(t, "new\none\ntwo\n", a.buf.String())
}

// R swaps the selection for the register's text.
func TestReplaceWithYanked(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	_ = a.regs.Write('"', []string{"X"})
	typeKeys(a, "wR")
	require.Equal(t, "Xbar", a.buf.String())
}

// Paste is one undo step, even over several selections.
func TestPasteUndo(t *testing.T) {
	a := &App{buf: text.New([]byte("a\nb"))}
	typeKeys(a, "Cyp")
	require.Equal(t, "aa\nbb", a.buf.String())
	typeKeys(a, "u")
	require.Equal(t, "a\nb", a.buf.String())
}

// An empty register: p does nothing and leaves no undo step.
func TestPasteEmpty(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	typeKeys(a, "p")
	require.Equal(t, "abc", a.buf.String())
	typeKeys(a, "iX")
	pressKey(a, tcell.KeyEsc)
	typeKeys(a, "u")
	require.Equal(t, "abc", a.buf.String())
}

// y and the verbs that act on a selection end Select mode.
func TestYankLeavesSelect(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	typeKeys(a, "vly")
	require.Equal(t, mode.Normal, a.mode)
	require.Equal(t, "yanked 1 selection to register \"", a.msg.text)

	typeKeys(a, "vP")
	require.Equal(t, mode.Normal, a.mode)
}

// The clipboard table: space y copies, space p pastes; space Y copies only
// the primary selection.
func TestClipboard(t *testing.T) {
	clip := &fakeClip{}
	a := &App{buf: text.New([]byte("ab\ncd"))}
	a.regs.Sys = clip

	typeKeys(a, "C y")
	require.Equal(t, "a\nc", clip.text)

	typeKeys(a, " Y")
	require.Equal(t, "c", clip.text)

	typeKeys(a, ",")
	clip.text = "Z"
	typeKeys(a, " p")
	require.Equal(t, "ab\ncZd", a.buf.String())
}

// Without a clipboard provider the message says what to install, and the
// default register keeps working.
func TestNoClipboardProvider(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	typeKeys(a, " y")
	require.True(t, a.msg.err)
	require.Contains(t, a.msg.text, "clipboard")

	typeKeys(a, "yp")
	require.Equal(t, "aabc", a.buf.String())
}
