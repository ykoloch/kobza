package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// Places in the jumplist ride along with edits above them.
func TestJumpsFollowEdits(t *testing.T) {
	a := &App{buf: text.New([]byte("0123456789\n"))}
	a.sel = text.Single(text.Range{Anchor: 6, Head: 7})
	a.pushJump()
	a.buf.Insert(0, []byte("abc"))
	require.Equal(t, 9, a.jumps.jumps[0].sel.Primary().Anchor, "text inserted before")
	a.buf.Delete(0, 5)
	require.Equal(t, 4, a.jumps.jumps[0].sel.Primary().Anchor, "text removed before")
	a.buf.Delete(2, 8)
	require.Equal(t, 2, a.jumps.jumps[0].sel.Primary().Anchor, "its own text gone: the start of the cut")
}
