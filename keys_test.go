package main

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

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
	require.Equal(t, text.Range{}, a.sel)
}

// The cap blocks digits only: other keys still work at the cap, q quits.
func TestCountCapKeepsKeys(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, "100000000")
	quit := a.handleKey(tcell.NewEventKey(tcell.KeyRune, 'q', tcell.ModNone))
	require.True(t, quit)
}
