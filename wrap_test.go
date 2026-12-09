package main

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/config"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/view"
)

// longLine is 15 words of 11 columns: in the 77 columns an 80 column window
// leaves a buffer of two lines, rows of 7 words, 7 words, and 1 word:
// [0, 77), [77, 154) and [154, 165).
var longLine = strings.Repeat("0123456789 ", 15)

// wrapApp is an App on a buffer, in a window of 80 columns, with soft wrap
// on and no indicator.
func wrapApp(src string, height int) *App {
	a := &App{buf: text.New([]byte(src)), height: height}
	a.cfg = config.Default()
	a.cfg.Editor.SoftWrap.Enable = true
	a.cfg.Editor.SoftWrap.WrapIndicator = ""
	return a
}

func cursorAtOffset(a *App, off int) {
	a.sel = text.Single(text.Range{Anchor: off, Head: off})
}

// j and k go one row of the screen, a part of a wrapped line, and keep the
// column they started in across rows, even over a shorter line.
func TestWrapVerticalMoves(t *testing.T) {
	a := wrapApp(longLine+"\nend", 10)
	cursorAtOffset(a, 5)

	steps := []struct {
		keys string
		want int
	}{
		{"j", 77 + 5},
		{"j", 154 + 5},
		{"j", 166 + 3}, // "end" is shorter: the cell after it
		{"k", 154 + 5}, // the goal column was kept
		{"k", 77 + 5},
		{"k", 5},
		{"k", 5}, // the top of the buffer
	}
	for i, s := range steps {
		typeKeys(a, s.keys)
		require.Equal(t, s.want, a.sel.Primary().Head, "step %d: %s", i, s.keys)
	}
}

// With wrap off a long line is one row again: j goes to the next line.
func TestWrapOffVerticalMoves(t *testing.T) {
	a := wrapApp(longLine+"\nend", 10)
	a.runCommand("toggle-soft-wrap")
	require.False(t, a.cfg.Editor.SoftWrap.Enable)
	cursorAtOffset(a, 5)
	typeKeys(a, "j")
	require.Equal(t, 166+3, a.sel.Primary().Head)

	a.runCommand("set soft-wrap on")
	require.True(t, a.cfg.Editor.SoftWrap.Enable)
	cursorAtOffset(a, 5)
	typeKeys(a, "j")
	require.Equal(t, 77+5, a.sel.Primary().Head)
}

// The screen follows the cursor through the rows of a line: it scrolls by
// a row, into the middle of the line, and out of it.
func TestWrapScrollFollowsRows(t *testing.T) {
	view.ScrollOff = 0
	defer func() { view.ScrollOff = 5 }()
	a := wrapApp(longLine+"\nend", 2)

	cursorAtOffset(a, 5)
	a.follow()
	require.Equal(t, view.Pos{}, view.Pos{Line: a.top, Sub: a.topSub})

	typeKeys(a, "jj") // the third row, the screen has two
	a.follow()
	require.Equal(t, view.Pos{Line: 0, Sub: 1}, view.Pos{Line: a.top, Sub: a.topSub})

	typeKeys(a, "j") // "end"
	a.follow()
	require.Equal(t, view.Pos{Line: 0, Sub: 2}, view.Pos{Line: a.top, Sub: a.topSub})

	typeKeys(a, "kkk")
	a.follow()
	require.Equal(t, view.Pos{}, view.Pos{Line: a.top, Sub: a.topSub})
}

// Ctrl+D scrolls half a screen of rows: a long line is as many as it takes.
func TestWrapHalfPage(t *testing.T) {
	view.ScrollOff = 0
	defer func() { view.ScrollOff = 5 }()
	a := wrapApp(longLine+"\n"+strings.Repeat("x\n", 7), 4)
	cursorAtOffset(a, 5)
	pressKey(a, tcell.KeyCtrlD)
	require.Equal(t, view.Pos{Line: 0, Sub: 2}, view.Pos{Line: a.top, Sub: a.topSub}, "two rows down: into the line")
	require.Equal(t, 154+5, a.sel.Primary().Head, "the cursor too, two rows")
	pressKey(a, tcell.KeyCtrlU)
	require.Equal(t, view.Pos{}, view.Pos{Line: a.top, Sub: a.topSub})
	require.Equal(t, 5, a.sel.Primary().Head)
}

// The window is not wide enough to wrap in: lines are not broken.
func TestWrapNarrowWindowDoesNotWrap(t *testing.T) {
	a := wrapApp(longLine+"\nend", 10)
	l := a.layoutOf(a.buf, &a.folds, 12)
	require.False(t, l.Wrap.Active(), "10 columns of text is below the least")
	require.True(t, a.layoutOf(a.buf, &a.folds, 80).Wrap.Active())
}
