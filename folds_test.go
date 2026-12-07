package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/view"
)

// j and k step over a fold as over one line.
func TestVerticalSkipsFold(t *testing.T) {
	a := newText("a\nb\nc\nd\ne\n")
	a.folds.Add(view.Fold{Start: 1, End: 3})
	typeKeys(a, "j")
	line, _ := a.buf.LineOf(a.sel.Primary().Cursor(a.buf))
	require.Equal(t, 1, line, "onto the fold's first line")
	typeKeys(a, "j")
	line, _ = a.buf.LineOf(a.sel.Primary().Cursor(a.buf))
	require.Equal(t, 4, line, "over the hidden lines")
	typeKeys(a, "k")
	line, _ = a.buf.LineOf(a.sel.Primary().Cursor(a.buf))
	require.Equal(t, 1, line, "and back")
	typeKeys(a, "2k")
	line, _ = a.buf.LineOf(a.sel.Primary().Cursor(a.buf))
	require.Equal(t, 0, line, "stops at the top")
}
