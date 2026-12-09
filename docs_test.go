package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// bufDir makes files in a temp dir, enters it and gives an App on scratch.
func bufDir(t *testing.T, files map[string]string) *App {
	t.Helper()
	t.Chdir(t.TempDir())
	for name, content := range files {
		require.NoError(t, os.WriteFile(name, []byte(content), 0o644))
	}
	return &App{buf: text.New(nil)}
}

func run(a *App, line string) bool { return a.runCommand(line) }

// The first file replaces the untouched scratch buffer; the next ones
// are buffers of their own, each remembering its cursor.
func TestBuffersOpen(t *testing.T) {
	a := bufDir(t, map[string]string{"a.go": "one two", "b.go": "three"})
	run(a, "o a.go")
	require.Len(t, a.docs, 1, "scratch was replaced")

	typeKeys(a, "w")
	moved := a.sel
	run(a, "o b.go")
	require.Len(t, a.docs, 2)
	require.Equal(t, "three", a.buf.String())

	run(a, "o a.go") // already open: switched to, not read again
	require.Len(t, a.docs, 2)
	require.Equal(t, "one two", a.buf.String())
	require.Equal(t, moved, a.sel, "the cursor stayed where it was")
}

// gn and gp go round the buffers; ga goes back to the last one.
func TestBuffersCycle(t *testing.T) {
	a := bufDir(t, map[string]string{"a": "A", "b": "B", "c": "C"})
	run(a, "o a")
	run(a, "o b")
	run(a, "o c")
	require.Equal(t, "c", a.path)

	typeKeys(a, "gn")
	require.Equal(t, "a", a.path, "wraps round")
	typeKeys(a, "gp")
	require.Equal(t, "c", a.path)
	typeKeys(a, "ga")
	require.Equal(t, "a", a.path, "the one before")
	typeKeys(a, "ga")
	require.Equal(t, "c", a.path, "and back")
}

// :bc closes a buffer unless it has changes; :bc! drops them. The last
// one is replaced by an empty scratch buffer.
func TestBuffersClose(t *testing.T) {
	a := bufDir(t, map[string]string{"a": "A", "b": "B"})
	run(a, "o a")
	run(a, "o b")
	typeKeys(a, "iX")
	pressKey(a, tcell.KeyEsc)
	run(a, "bc")
	require.True(t, a.msg.err)
	require.Len(t, a.docs, 2)

	run(a, "bc!")
	require.Len(t, a.docs, 1)
	require.Equal(t, "a", a.path, "the other one is current")

	run(a, "bc")
	require.Len(t, a.docs, 1)
	require.Equal(t, "", a.path)
	require.Equal(t, "", a.buf.String())
}

// :q is refused while any buffer has changes, not only the current one;
// :wa saves them all and :rla rereads them all.
func TestBuffersWriteReloadQuit(t *testing.T) {
	a := bufDir(t, map[string]string{"a": "A", "b": "B"})
	run(a, "o a")
	typeKeys(a, "iX")
	pressKey(a, tcell.KeyEsc)
	run(a, "o b")
	require.False(t, a.modified(), "the current one is clean")
	require.False(t, run(a, "q"), "but a is not")
	require.True(t, a.msg.err)

	run(a, "wa")
	got, _ := os.ReadFile("a")
	require.Equal(t, "XA", string(got))
	require.Equal(t, "b", a.path, "back where it was")
	require.True(t, run(a, "q"))

	require.NoError(t, os.WriteFile("b", []byte("changed outside"), 0o644))
	require.NoError(t, os.WriteFile("a", []byte("also"), 0o644))
	run(a, "rla")
	require.Equal(t, "changed outside", a.buf.String())
	typeKeys(a, "gn")
	require.Equal(t, "also", a.buf.String())
}

// :wq writes and quits only if nothing else is unsaved.
func TestBuffersWriteQuit(t *testing.T) {
	a := bufDir(t, map[string]string{"a": "A", "b": "B"})
	run(a, "o a")
	typeKeys(a, "iX")
	pressKey(a, tcell.KeyEsc)
	run(a, "o b")
	typeKeys(a, "iY")
	pressKey(a, tcell.KeyEsc)
	require.False(t, run(a, "wq"), "a still has changes")
	require.True(t, run(a, "wqa"))
	got, _ := os.ReadFile(filepath.Join(".", "a"))
	require.Equal(t, "XA", string(got))
}

// The buffer picker lists them with a modified flag and the current one
// marked; Enter switches.
func TestBufferPicker(t *testing.T) {
	a := bufDir(t, map[string]string{"a": "A", "b": "B"})
	run(a, "o a")
	run(a, "o b")
	typeKeys(a, " b")
	require.NotNil(t, a.picker)
	typeKeys(a, "a")
	pressKey(a, tcell.KeyEnter)
	require.Equal(t, "a", a.path)
}

// :b takes a number or a part of the path.
func TestBufferArg(t *testing.T) {
	a := bufDir(t, map[string]string{"alpha": "A", "beta": "B"})
	run(a, "o alpha")
	run(a, "o beta")
	run(a, "b 1")
	require.Equal(t, "alpha", a.path)
	run(a, "b bet")
	require.Equal(t, "beta", a.path)
	run(a, "b zzz")
	require.True(t, a.msg.err)
}

// The same file under another name is the same buffer: a link to it, or on
// a case-insensitive disk (macOS) the name in other letters.
func TestOpenSameFileOtherNameSwitches(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.txt")
	other := filepath.Join(dir, "other.txt")
	require.NoError(t, os.WriteFile(real, []byte("real"), 0o644))
	require.NoError(t, os.WriteFile(other, []byte("other"), 0o644))
	link := filepath.Join(dir, "link.txt")
	require.NoError(t, os.Symlink(real, link))

	a := &App{buf: text.New(nil)}
	a.open(real)
	a.open(other)
	a.open(link)

	require.Equal(t, "real", a.buf.String(), "the link is the first file")
	require.Len(t, a.docs, 2)
}
