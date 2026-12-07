package main

import (
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/textobject"
)

// pending values after mi and ma, waiting for the object's char; not keys.
const (
	pendingInner  rune = 1
	pendingAround rune = 2
)

// selectObject replaces every selection with the object around its
// cursor: w and W for words, m for the closest bracket pair, a pair's char
// for that pair. A selection with no such object stays as it is.
func (a *App) selectObject(ch rune, around bool, count int) {
	// f, t, a, c, T, e: parts of the program, from the syntax tree
	if a.selectSyntax(ch, around, count) {
		return
	}
	found := false
	a.sel = a.sel.Transform(func(r text.Range) text.Range {
		var got text.Range
		var ok bool
		switch {
		case ch == 'w' || ch == 'W':
			got, ok = textobject.Word(a.buf, r, around, ch == 'W'), true
		case ch == 'm':
			got, ok = textobject.Closest(a.buf, r, around, count)
		default:
			got, ok = textobject.Pair(a.buf, r, ch, around, count)
		}
		found = found || ok
		return got
	})
	if !found {
		a.msg = message{text: "no such object here", err: true}
	}
	a.leaveSelect()
}
