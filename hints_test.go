package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/render"
	"github.com/ykoloch/kobza/internal/text"
)

// Hints ride along with edits instead of blinking until the server answers.
func TestHintsFollowEdits(t *testing.T) {
	buf := text.New([]byte("ab\ncd\n"))
	h := &inlayState{buf: buf, hints: []hintAt{{1, render.Hint{Text: "p"}}, {4, render.Hint{Text: "q"}}}}
	buf.Watch(func(s, r, a int) { h.shift(buf, s, r, a) })
	buf.Insert(0, []byte("xx"))
	require.Equal(t, []int{3, 6}, []int{h.hints[0].off, h.hints[1].off})
	buf.Delete(2, 4) // takes the first hint's byte
	require.Len(t, h.hints, 1)
	require.Equal(t, 4, h.hints[0].off)
}
