package main

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/config"
	"github.com/ykoloch/kobza/internal/render"
	"github.com/ykoloch/kobza/internal/text"
)

// ctrlW then a key, as the event loop gets them.
func ctrlW(a *App, keys string) {
	pressKey(a, tcell.KeyCtrlW)
	typeKeys(a, keys)
}

func cursor(a *App) int { return a.sel.Primary().Cursor(a.buf) }

// A split shows the same buffer in a new window that takes the cursor
// along; the old one keeps its place.
func TestSplitShowsTheSameBufferAndMovesFocus(t *testing.T) {
	a := &App{buf: text.New([]byte("abc\ndef"))}
	require.Equal(t, 1, a.windowCount())
	ctrlW(a, "v")
	require.Equal(t, 2, a.windowCount())
	require.Equal(t, 2, a.wins.active)
	require.Equal(t, "abc\ndef", a.buf.String())
}

// Each window has its own cursor and scroll: going back finds the old
// one where it was left.
func TestWindowsKeepTheirOwnCursor(t *testing.T) {
	a := &App{buf: text.New([]byte("abc\ndef\nghi"))}
	typeKeys(a, "j") // cursor on "def"
	was := cursor(a)
	ctrlW(a, "v")
	typeKeys(a, "jj") // the new window moves on
	moved := cursor(a)
	require.NotEqual(t, was, moved)

	ctrlW(a, "h")
	require.Equal(t, 1, a.wins.active)
	require.Equal(t, was, cursor(a))
	ctrlW(a, "l")
	require.Equal(t, moved, cursor(a))
}

// Direction keys go to the neighbour on that side, and stop at the edge.
func TestWindowNavigationFollowsTheLayout(t *testing.T) {
	a := &App{buf: text.New([]byte("x"))}
	ctrlW(a, "v") // 1 | 2, in 2
	ctrlW(a, "s") // 1 | (2 / 3), in 3
	require.Equal(t, 3, a.wins.active)

	ctrlW(a, "k")
	require.Equal(t, 2, a.wins.active)
	ctrlW(a, "k")
	require.Equal(t, 2, a.wins.active, "nothing above")
	ctrlW(a, "h")
	require.Equal(t, 1, a.wins.active)
	ctrlW(a, "h")
	require.Equal(t, 1, a.wins.active, "nothing left")
	ctrlW(a, "l")
	require.Equal(t, 2, a.wins.active, "the upper one shares as much, and comes first")
	ctrlW(a, "j")
	require.Equal(t, 3, a.wins.active)
}

// w walks the windows in layout order and wraps; W goes back.
func TestCycleWindows(t *testing.T) {
	a := &App{buf: text.New([]byte("x"))}
	ctrlW(a, "v")
	ctrlW(a, "v") // 1 2 3, in 3
	require.Equal(t, 3, a.wins.active)
	ctrlW(a, "w")
	require.Equal(t, 1, a.wins.active, "wraps round")
	ctrlW(a, "w")
	require.Equal(t, 2, a.wins.active)
	ctrlW(a, "W")
	require.Equal(t, 1, a.wins.active)
	ctrlW(a, "W")
	require.Equal(t, 3, a.wins.active, "and back the other way")
}

// An edit made in one window moves the cursor of the other one that shows
// the same text: 5 bytes typed at the start push "def" along.
func TestOtherWindowsFollowEdits(t *testing.T) {
	a := &App{buf: text.New([]byte("abc\ndef"))}
	typeKeys(a, "j") // "def" is at 4
	ctrlW(a, "v")
	typeKeys(a, "kiHello")
	pressKey(a, tcell.KeyEsc)

	ctrlW(a, "h")
	require.Equal(t, 4+len("Hello"), cursor(a))
}

// A cursor left past the end by an edit that bypasses the watcher (undo)
// is pulled back inside the text when its window is entered.
func TestWindowSelectionIsClamped(t *testing.T) {
	a := &App{buf: text.New([]byte("abcdef"))}
	typeKeys(a, "$") // somewhere near the end
	ctrlW(a, "v")
	ctrlW(a, "h")
	a.buf.Delete(0, a.buf.Len()) // the other window's text is gone
	ctrlW(a, "l")
	require.LessOrEqual(t, cursor(a), a.buf.Len())
}

// q closes the active window and the focus goes to a neighbour; the
// buffer stays.
func TestCloseWindow(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	ctrlW(a, "v")
	ctrlW(a, "q")
	require.Equal(t, 1, a.windowCount())
	require.Equal(t, 1, a.wins.active)
	require.Equal(t, "abc", a.buf.String())

	ctrlW(a, "q")
	require.Equal(t, "this is the only window", a.msg.text, "the last one stays")
}

func TestOnlyKeepsTheActiveWindow(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	ctrlW(a, "v")
	ctrlW(a, "s")
	ctrlW(a, "h") // somewhere in the middle
	active := a.wins.active
	ctrlW(a, "o")
	require.Equal(t, 1, a.windowCount())
	require.Equal(t, active, a.wins.active)
}

// A window needs room: on a tiny screen the split is refused and nothing
// is left half-made.
func TestSplitRefusedWithoutRoom(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	for range 20 {
		ctrlW(a, "s")
	}
	n := a.windowCount()
	require.Less(t, n, 20, "the split stops when windows can't shrink further")
	require.True(t, a.msg.err)
	for _, r := range a.windowRects() {
		require.GreaterOrEqual(t, r.H, minWindowHeight)
		require.GreaterOrEqual(t, r.W, minWindowWidth)
	}
}

// Windows may show different buffers: moving between them switches the
// current buffer, with its own cursor and text.
func TestWindowsShowDifferentBuffers(t *testing.T) {
	a := bufDir(t, map[string]string{"a.txt": "alpha", "b.txt": "beta"})
	run(a, "o a.txt")
	run(a, "vs b.txt")
	require.Equal(t, 2, a.windowCount())
	require.Equal(t, "beta", a.buf.String())

	ctrlW(a, "h")
	require.Equal(t, "alpha", a.buf.String())
	require.Equal(t, "a.txt", a.path)
	ctrlW(a, "l")
	require.Equal(t, "beta", a.buf.String())
	require.Equal(t, "b.txt", a.path)
}

// :q closes a window; from the last one it quits. A window that holds the
// only view of changed text refuses to close, :q! doesn't.
func TestQuitClosesWindowsThenTheEditor(t *testing.T) {
	a := bufDir(t, map[string]string{"a.txt": "alpha", "b.txt": "beta"})
	run(a, "o a.txt")
	run(a, "vs b.txt")

	typeKeys(a, "ix")
	pressKey(a, tcell.KeyEsc)
	require.False(t, run(a, "q"), "not the editor yet")
	require.Equal(t, 2, a.windowCount(), "b.txt has changes and no other window shows it")
	require.True(t, a.msg.err)

	require.False(t, run(a, "q!"))
	require.Equal(t, 1, a.windowCount())
	require.Equal(t, "alpha", a.buf.String())

}

// With two windows on one buffer, the changes are not lost by closing one.
func TestQuitWindowOfSharedBufferWithChanges(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	ctrlW(a, "v")
	typeKeys(a, "ix")
	pressKey(a, tcell.KeyEsc)
	require.False(t, run(a, "q"))
	require.Equal(t, 1, a.windowCount())
	require.Equal(t, "xabc", a.buf.String())

	require.False(t, run(a, "q"), "now it is the last window: the changes block the quit")
	require.True(t, a.msg.err)
	require.True(t, run(a, "q!"))
}

// :qa quits regardless of windows.
func TestQuitAllIgnoresWindows(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	ctrlW(a, "v")
	require.True(t, run(a, "qa"))
}

// Closing a buffer that another window shows hands that window the
// buffer that took its place.
func TestClosingABufferRetargetsWindows(t *testing.T) {
	a := bufDir(t, map[string]string{"a.txt": "alpha", "b.txt": "beta"})
	run(a, "o a.txt")
	run(a, "vs b.txt") // 1 shows a.txt, 2 shows b.txt
	ctrlW(a, "h")
	run(a, "bc") // closes a.txt in window 1
	ctrlW(a, "l")
	require.Equal(t, "beta", a.buf.String())
	ctrlW(a, "h")
	require.Equal(t, "beta", a.buf.String(), "window 1 now shows what was left")
}

// The windows' draw data: the others are listed with their text, and the
// active one is not among them.
func TestWindowsViewListsTheOthers(t *testing.T) {
	a := bufDir(t, map[string]string{"a.txt": "alpha", "b.txt": "beta"})
	run(a, "o a.txt")
	run(a, "vs b.txt")
	v := a.windowsView()
	require.Equal(t, 2, v.Active)
	require.Len(t, v.Others, 1)
	require.Equal(t, "alpha", v.Others[1].Buf.String())
	require.Equal(t, "a.txt", v.Others[1].Status.Path)
}

// The space menu has the window entry, and the window menu lists the
// C-w table.
func TestWindowMenu(t *testing.T) {
	a := &App{buf: text.New(nil)}
	var keys []string
	for _, r := range a.windowMenu().Rows {
		keys = append(keys, r[0])
	}
	require.ElementsMatch(t, []string{"v", "s", "h", "j", "k", "l", "w", "W", "q", "o"}, keys)

	typeKeys(a, " w")
	require.Equal(t, pendingWindow, a.pending)
	typeKeys(a, "v")
	require.Equal(t, 2, a.windowCount())
}

// The real loop with two windows: both are drawn, the divider is between
// them, and the keys reach the right window.
func TestRunDrawsWindows(t *testing.T) {
	a := bufDir(t, map[string]string{"a.txt": "alpha\nbeta\n"})
	a.cfg = config.Default()
	scr := tcell.NewSimulationScreen("UTF-8")
	require.NoError(t, scr.Init())
	scr.SetSize(80, 24)
	t.Cleanup(scr.Fini)
	a.scr = scr
	require.NoError(t, a.setTheme(config.DefaultTheme))
	run(a, "o a.txt")

	done := make(chan struct{})
	go func() {
		a.Run()
		close(done)
	}()
	scr.InjectKey(tcell.KeyCtrlW, 0, tcell.ModNone)
	for _, r := range "v:qa" {
		scr.InjectKey(tcell.KeyRune, r, tcell.ModNone)
	}
	scr.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	<-done

	// the last frame is the one drawn before Enter: ":qa" is on the command line
	row := func(y int) string {
		cells, w, _ := scr.GetContents()
		var sb strings.Builder
		for x := range w {
			if len(cells[y*w+x].Runes) > 0 {
				sb.WriteRune(cells[y*w+x].Runes[0])
			}
		}
		return sb.String()
	}
	require.Equal(t, "alpha", row(0)[3:8])
	require.Equal(t, '│', []rune(row(0))[40])
	require.Equal(t, "alpha", string([]rune(row(0))[44:49]), "the new window shows the same text")
	status := []rune(row(22))
	require.Contains(t, string(status[:40]), "a.txt")
	require.NotContains(t, string(status[:40]), "COMMAND", "no mode chip in the window without the cursor")
	require.Contains(t, string(status[41:]), "COMMAND")
	require.Equal(t, ":qa", strings.TrimSpace(row(23)))
}

// Hints ask for the lines of every window that shows the buffer, so a
// window the cursor left still has them when the other one is elsewhere.
func TestHintSpanCoversEveryWindowOfTheBuffer(t *testing.T) {
	src := strings.Repeat("line\n", 200)
	a := &App{buf: text.New([]byte(src))}
	a.height = 10
	from, to := a.hintSpan()
	require.Equal(t, [2]int{0, 20}, [2]int{from, to}, "one window: its screen and a margin of one below")

	ctrlW(a, "v")
	a.wins.byID[1].top = 100 // the old window is far down
	a.top = 0
	from, to = a.hintSpan()
	require.Equal(t, 0, from)
	require.Greater(t, to, 100, "the other window's lines are asked for too")
}

// A window without the cursor draws its buffer's hints, diagnostics and
// signs: they don't wait for the focus.
func TestInactiveWindowGetsHints(t *testing.T) {
	a := &App{buf: text.New([]byte("x := 1\n"))}
	a.cfg = config.Default()
	a.cfg.Editor.LSP.DisplayInlayHints = true
	mine := a.buf
	a.inlayFor(mine).hints = []hintAt{{1, render.Hint{Text: " int"}}}
	ctrlW(a, "v")

	v := a.windowsView()
	require.Equal(t, " int", v.Others[1].Status.Hints[1][0].Text)

	// off in the config: none
	a.cfg.Editor.LSP.DisplayInlayHints = false
	require.Empty(t, a.windowsView().Others[1].Status.Hints)
}

// A buffer's hints stay while another one is current, and follow edits once,
// however many times it was current in between.
func TestHintsSurviveSwitchingBuffers(t *testing.T) {
	a := bufDir(t, map[string]string{"a.txt": "abc", "b.txt": "def"})
	a.cfg = config.Default()
	a.cfg.Editor.LSP.DisplayInlayHints = true
	run(a, "o a.txt")
	first := a.buf
	a.inlayFor(first).hints = []hintAt{{2, render.Hint{Text: "h"}}}

	run(a, "o b.txt")
	run(a, "o a.txt")
	run(a, "o b.txt")
	run(a, "o a.txt")
	require.Same(t, a.inlayFor(first), a.inlays[first])

	first.Insert(0, []byte("XX"))
	require.Equal(t, 4, a.inlayFor(first).hints[0].off, "shifted by the two bytes, once")
}
