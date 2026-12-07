package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// newFileApp is an App over a file with content, loaded like open does.
func newFileApp(t *testing.T, content string) *App {
	t.Helper()
	path := filepath.Join(t.TempDir(), "f.txt")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	a := &App{buf: text.New([]byte(content)), path: path}
	a.saved = a.buf.Version()
	return a
}

// :reload throws away unsaved edits for the disk's content, with no
// questions, and the buffer counts as saved.
func TestReloadDiscardsChanges(t *testing.T) {
	a := newFileApp(t, "foo bar")
	typeKeys(a, "dd")
	require.True(t, a.modified())

	a.runCommand("reload")

	require.Equal(t, "foo bar", a.buf.String())
	require.False(t, a.modified())
}

// A change made outside lands in the buffer; the cursor stays where it
// was, pulled back inside the new, shorter text.
func TestReloadPicksUpDisk(t *testing.T) {
	a := newFileApp(t, "foo bar baz")
	typeKeys(a, "ww")
	require.NoError(t, os.WriteFile(a.path, []byte("ab"), 0o644))

	a.runCommand("rl")

	require.Equal(t, "ab", a.buf.String())
	require.LessOrEqual(t, a.sel.Primary().Head, 2)
	require.LessOrEqual(t, a.sel.Primary().Anchor, 2)
}

// Reload is an undo step: u brings the old text back, and the buffer is
// modified again, since it no longer matches the file.
func TestReloadUndo(t *testing.T) {
	a := newFileApp(t, "old")
	require.NoError(t, os.WriteFile(a.path, []byte("new"), 0o644))

	a.runCommand("reload")
	require.Equal(t, "new", a.buf.String())
	require.False(t, a.modified())

	typeKeys(a, "u")
	require.Equal(t, "old", a.buf.String())
	require.True(t, a.modified())
}

// Same content on disk: nothing to do, no empty undo step.
func TestReloadSameContentNoStep(t *testing.T) {
	a := newFileApp(t, "same")
	a.runCommand("reload")
	typeKeys(a, "u")
	require.Equal(t, "same", a.buf.String())
}

// A cursor left in the middle of a rune by the new content steps back to
// the rune's start.
func TestReloadCursorOffMidRune(t *testing.T) {
	a := newFileApp(t, "abcdef")
	a.sel = text.Single(text.Range{Anchor: 3, Head: 3})
	require.NoError(t, os.WriteFile(a.path, []byte("яяяя"), 0o644))

	a.runCommand("reload")

	require.Equal(t, text.Range{Anchor: 2, Head: 2}, a.sel.Primary())
}

// A file that's gone is an error in the footer, and the buffer is kept.
func TestReloadMissingFile(t *testing.T) {
	a := newFileApp(t, "keep")
	require.NoError(t, os.Remove(a.path))

	a.runCommand("reload")

	require.True(t, a.msg.err)
	require.Equal(t, "keep", a.buf.String())
}

// No path, nothing to reload from: quiet no-op, like Helix.
func TestReloadNoPath(t *testing.T) {
	a := &App{buf: text.New([]byte("scratch"))}
	a.runCommand("reload")
	require.Equal(t, "scratch", a.buf.String())
	require.Empty(t, a.msg.text)
}
