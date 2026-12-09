package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/config"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/vcs"
)

// editedOutside writes content to path as another program would, and makes
// sure the file's time differs from before: two writes in a tick of the
// filesystem's clock would look the same.
func editedOutside(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	later := time.Now().Add(time.Duration(len(content)+1) * time.Minute)
	require.NoError(t, os.Chtimes(path, later, later))
}

// typed makes an edit of the buffer: an X typed at its start.
func typed(a *App) {
	typeKeys(a, "iX")
	pressKey(a, tcell.KeyEscape)
}

// watched is an App over a file, with the disk watch on and the file's
// state noted, as open leaves it.
func watched(t *testing.T, content string) *App {
	t.Helper()
	a := newFileApp(t, content)
	a.cfg = config.Default()
	a.noteDisk(a.path, diskStamp(a.path))
	return a
}

// A file changed outside, over a buffer with no edits, is read again, the
// user told in the footer, and u brings the old text back.
func TestDiskChangeReloadsCleanBuffer(t *testing.T) {
	a := watched(t, "old text")
	editedOutside(t, a.path, "new text")

	a.checkDisk()

	require.Equal(t, "new text", a.buf.String())
	require.False(t, a.modified())
	require.False(t, a.msg.err)
	require.Contains(t, a.msg.text, "f.txt")

	typeKeys(a, "u")
	require.Equal(t, "old text", a.buf.String())
}

// Nothing changed, nothing done: not a message, not an undo step.
func TestDiskUnchangedDoesNothing(t *testing.T) {
	a := watched(t, "same")
	a.checkDisk()
	require.Empty(t, a.msg.text)
	typeKeys(a, "u")
	require.Equal(t, "same", a.buf.String())
}

// The file touched but with the same text is no change for the buffer: no
// message and no empty undo step, and it isn't looked at again.
func TestDiskTouchedSameContentIsQuiet(t *testing.T) {
	a := watched(t, "same")
	editedOutside(t, a.path, "same")
	a.checkDisk()
	require.Empty(t, a.msg.text)
	require.Equal(t, diskStamp(a.path), a.disk[absPath(a.path)], "the new time is noted")
	typeKeys(a, "u")
	require.Equal(t, "same", a.buf.String())
}

// What we write ourselves is not someone else's change.
func TestDiskOwnWriteIsNotAChange(t *testing.T) {
	a := watched(t, "abc")
	typed(a)
	require.True(t, a.write(nil))
	a.msg = message{}

	a.checkDisk()

	require.Empty(t, a.msg.text)
	require.Equal(t, "Xabc", a.buf.String())
}

// A buffer with edits of its own is not touched: the user is told once,
// and :w refuses to write over the other change until :w! or :reload.
func TestDiskChangeOverEditedBufferWarns(t *testing.T) {
	a := watched(t, "abc")
	typed(a)
	editedOutside(t, a.path, "outside")

	a.checkDisk()
	require.Equal(t, "Xabc", a.buf.String(), "the edits stay")
	require.True(t, a.modified())
	require.True(t, a.msg.err)
	require.Contains(t, a.msg.text, ":w!")

	// once per change, not once a second
	a.msg = message{}
	a.checkDisk()
	require.Empty(t, a.msg.text)

	require.False(t, a.write(nil), "writing would lose the other change")
	require.True(t, a.msg.err)
	disk, _ := os.ReadFile(a.path)
	require.Equal(t, "outside", string(disk))

	require.True(t, a.writeFile(nil, true), ":w! does")
	disk, _ = os.ReadFile(a.path)
	require.Equal(t, "Xabc", string(disk))
	require.True(t, a.write(nil), "and after it the file is ours again")
}

// :reload is the way to take the other change over unsaved edits, and a
// write is fine after it.
func TestDiskReloadClearsTheWarning(t *testing.T) {
	a := watched(t, "abc")
	typed(a)
	editedOutside(t, a.path, "outside")
	a.checkDisk()

	a.runCommand("reload")

	require.Equal(t, "outside", a.buf.String())
	require.True(t, a.write(nil))
}

// A file that was never read here has no record: writing it is as before.
func TestDiskWriteUnknownFileIsAllowed(t *testing.T) {
	a := newFileApp(t, "abc")
	editedOutside(t, a.path, "other")
	require.True(t, a.write(nil))
}

// The file is gone: the buffer stays, and the next write makes it again.
func TestDiskFileDeleted(t *testing.T) {
	a := watched(t, "keep")
	require.NoError(t, os.Remove(a.path))

	a.checkDisk()
	require.Equal(t, "keep", a.buf.String())
	require.Contains(t, a.msg.text, "deleted")

	a.msg = message{}
	a.checkDisk()
	require.Empty(t, a.msg.text, "said once")

	require.True(t, a.write(nil))
	disk, err := os.ReadFile(a.path)
	require.NoError(t, err)
	require.Equal(t, "keep", string(disk))
}

// A file that appears where a new buffer's file would be is a change too.
func TestDiskFileAppears(t *testing.T) {
	a := &App{buf: text.New(nil), cfg: config.Default()}
	a.open(filepath.Join(t.TempDir(), "new.txt"))
	editedOutside(t, a.path, "someone made it")

	a.checkDisk()

	require.Equal(t, "someone made it", a.buf.String())
}

// Switched off in the config, the files are left alone; the :w guard stays.
func TestDiskAutoReloadOff(t *testing.T) {
	a := watched(t, "old")
	a.cfg.Editor.AutoReload = false
	editedOutside(t, a.path, "new")
	a.checkDisk()
	require.Equal(t, "old", a.buf.String())
	require.False(t, a.write(nil))
}

// In Insert mode the text under the cursor stays: the file is read when the
// mode is left.
func TestDiskNotReloadedInInsert(t *testing.T) {
	a := watched(t, "old")
	a.mode = mode.Insert
	editedOutside(t, a.path, "new")
	a.checkDisk()
	require.Equal(t, "old", a.buf.String())

	a.mode = mode.Normal
	a.checkDisk()
	require.Equal(t, "new", a.buf.String())
}

// A buffer that isn't the one in front is read again too, and the user is
// left where they were: the buffer, the previous one and the keys typed.
func TestDiskReloadsOtherBuffer(t *testing.T) {
	dir := t.TempDir()
	one, two := filepath.Join(dir, "one.txt"), filepath.Join(dir, "two.txt")
	require.NoError(t, os.WriteFile(one, []byte("one"), 0o644))
	require.NoError(t, os.WriteFile(two, []byte("two"), 0o644))
	a := &App{buf: text.New(nil), cfg: config.Default()}
	a.open(one)
	a.open(two)
	a.open(one)
	cur, prev := a.cur, a.prev
	a.count, a.pending = 3, 'g'
	editedOutside(t, two, "two, changed")

	a.checkDisk()

	require.Equal(t, "one", a.buf.String())
	require.Equal(t, cur, a.cur)
	require.Equal(t, prev, a.prev)
	require.Equal(t, 3, a.count)
	require.Equal(t, 'g', a.pending)
	a.switchTo(a.docIndex(two))
	require.Equal(t, "two, changed", a.buf.String())
}

// The cursor stays on its line of text when the file gains lines above it:
// the offset moves, the place doesn't.
func TestDiskReloadKeepsCursorOnItsLine(t *testing.T) {
	a := watched(t, "a\nb\ncursor here\nd")
	a.sel = text.Single(text.Range{Anchor: 7, Head: 7}) // line 2, column 4
	line, col := a.buf.LineOf(7)

	editedOutside(t, a.path, "new 1\nnew 2\na\nb\ncursor here\nd")
	a.checkDisk()

	got, _ := a.buf.LineOf(a.sel.Primary().Head)
	require.Equal(t, line+2, got)
	_, gotCol := a.buf.LineOf(a.sel.Primary().Head)
	require.Equal(t, col, gotCol, "and the column")
}

// Where a line of the old text goes in the new one, hunk by hunk.
func TestCarryLine(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		line int
		want int
	}{
		{"unchanged text", "a\nb\nc", "a\nb\nc", 2, 2},
		{"lines added above", "a\nb", "x\ny\na\nb", 1, 3},
		{"lines removed above", "x\ny\na\nb", "a\nb", 3, 1},
		{"before the change", "a\nb\nc", "a\nb\nX\nY\nc", 1, 1},
		{"after the change", "a\nb\nc", "a\nb\nX\nY\nc", 2, 4},
		{"a line rewritten stays", "a\nb\nc", "a\nB\nc", 1, 1},
		{"a changed stretch keeps the distance from its top", "a\nb\nc\nd\ne", "a\nB\nC\nD\ne", 2, 2},
		{"a changed stretch that shrank: its last line", "a\nb\nc\nd\ne", "a\nX\ne", 3, 1},
		{"lines removed under it: the line after the cut", "a\nb\nc\nd", "a\nd", 2, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, carryLine(vcs.Diff([]byte(c.old), []byte(c.new)), c.line))
		})
	}
}
