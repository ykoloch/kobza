package main

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// pendingAfter is what the bottom row shows after the keys typed into an
// editor that has not run a command yet.
func pendingAfter(keys string) string {
	a := &App{buf: text.New([]byte("one two\nthree four\nfive"))}
	typeKeys(a, keys)
	return a.pendingKeys()
}

// Whatever is half typed is shown as typed, and the row is empty again
// when the command is done.
func TestPendingKeys(t *testing.T) {
	cases := []struct{ name, keys, want string }{
		{"nothing", "", ""},
		{"a count", "2", "2"},
		{"a longer count", "23", "23"},
		{"a prefix", "g", "g"},
		{"space is drawn as a symbol", " ", "␣"},
		{"the next-diagnostic prefix", "]", "]"},
		{"fold prefix", "z", "z"},
		{"find waits for its char", "f", "f"},
		{"find with a count", "3f", "3f"},
		{"replace", "r", "r"},
		{"a count before the match prefix", "2m", "2m"},
		{"inside", "2mi", "2mi"},
		{"around", "ma", "ma"},
		{"surround add", "ms", "ms"},
		{"surround delete", "md", "md"},
		{"surround replace waits for the old pair", "mr", "mr"},
		{"and then for the new one", "mr(", "mr("},
		{"window prefix by space", " w", "C-w"},
		{"a command that is done leaves nothing", "w", ""},
		{"a prefix that is done leaves nothing", "gg", ""},
		{"a finished count leaves nothing", "2w", ""},
		{"an unknown second key cancels", "gq", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, pendingAfter(c.keys))
		})
	}
}

func TestPendingKeysWindowPrefix(t *testing.T) {
	a := &App{buf: text.New([]byte("x"))}
	pressKey(a, tcell.KeyCtrlW)
	require.Equal(t, "C-w", a.pendingKeys())
}

// Esc clears it.
func TestPendingKeysEsc(t *testing.T) {
	a := &App{buf: text.New([]byte("x"))}
	typeKeys(a, "2m")
	require.Equal(t, "2m", a.pendingKeys())
	pressKey(a, tcell.KeyEsc)
	require.Equal(t, "", a.pendingKeys())
}

// The count of an earlier command is not shown with a later prefix.
func TestPendingKeysForgetsTheOldCount(t *testing.T) {
	a := &App{buf: text.New([]byte("a b c d e f g"))}
	typeKeys(a, "3w")
	typeKeys(a, "m")
	require.Equal(t, "m", a.pendingKeys())
}
