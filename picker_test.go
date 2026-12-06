package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// pickerDir makes a temp project, enters it, and returns an App on
// scratch: space f walks the current folder.
func pickerDir(t *testing.T, files map[string]string) *App {
	t.Helper()
	t.Chdir(t.TempDir())
	for name, content := range files {
		require.NoError(t, os.WriteFile(name, []byte(content), 0o644))
	}
	return &App{buf: text.New(nil)}
}

// space waits for its key and shows the menu meanwhile; f opens the file
// picker. Any other key closes the menu and does nothing else.
func TestSpaceMenu(t *testing.T) {
	a := pickerDir(t, map[string]string{"a.go": "x"})
	typeKeys(a, " ")
	require.Equal(t, ' ', a.pending, "waiting for the key")

	typeKeys(a, "j")
	require.Zero(t, a.pending)
	require.Nil(t, a.picker)
	require.Equal(t, text.Range{}, a.sel, "j didn't fall through to a motion")

	// a special key cancels too: the menu doesn't hang on Enter
	typeKeys(a, " ")
	pressKey(a, tcell.KeyEnter)
	require.Zero(t, a.pending)

	typeKeys(a, " f")
	require.NotNil(t, a.picker)
	require.Equal(t, 1, a.picker.Total())
}

// The open picker takes every key: runes filter, they don't edit or move.
// Enter opens the selected file, replacing the scratch buffer.
func TestPickerOpen(t *testing.T) {
	a := pickerDir(t, map[string]string{"main.go": "package main\n", "app.go": "x"})
	typeKeys(a, " fmain")
	require.Equal(t, "main", a.picker.Query())
	require.Equal(t, "", a.buf.String(), "typing went to the query")

	pressKey(a, tcell.KeyEnter)
	require.Nil(t, a.picker, "closed")
	require.Equal(t, "main.go", a.path)
	require.Equal(t, "package main\n", a.buf.String())
	require.False(t, a.modified(), "fresh from disk")
}

// Down, Tab and Ctrl+N move down, Up, Shift+Tab and Ctrl+P up; Backspace
// edits the query; Esc closes without opening anything.
func TestPickerKeys(t *testing.T) {
	a := pickerDir(t, map[string]string{"a.go": "", "b.go": "", "c.go": ""})
	typeKeys(a, " f")
	for _, k := range []tcell.Key{tcell.KeyDown, tcell.KeyTab, tcell.KeyCtrlN} {
		before := a.picker.Cursor()
		pressKey(a, k)
		require.Equal(t, (before+1)%3, a.picker.Cursor(), "key %v", k)
	}
	for _, k := range []tcell.Key{tcell.KeyUp, tcell.KeyBacktab, tcell.KeyCtrlP} {
		before := a.picker.Cursor()
		pressKey(a, k)
		require.Equal(t, (before+2)%3, a.picker.Cursor(), "key %v", k)
	}

	typeKeys(a, "zz")
	pressKey(a, tcell.KeyBackspace2)
	require.Equal(t, "z", a.picker.Query())

	pressKey(a, tcell.KeyEscape)
	require.Nil(t, a.picker)
	require.Equal(t, "", a.path, "nothing opened")
}

// Enter on an empty match list just closes.
func TestPickerEnterNoMatch(t *testing.T) {
	a := pickerDir(t, map[string]string{"a.go": ""})
	typeKeys(a, " fqq")
	pressKey(a, tcell.KeyEnter)
	require.Nil(t, a.picker)
	require.Equal(t, "", a.path)
}

// Unsaved changes block opening another file, like :q blocks quitting:
// the buffer stays, an error says why.
func TestOpenModified(t *testing.T) {
	a := pickerDir(t, map[string]string{"a.go": "x"})
	typeKeys(a, "iy")
	pressKey(a, tcell.KeyEscape)

	typeKeys(a, " fa")
	pressKey(a, tcell.KeyEnter)
	require.Equal(t, "y", a.buf.String())
	require.Equal(t, "", a.path)
	require.True(t, a.msg.err)
}

// :o (and :open, :e, :edit) opens by name; a missing file is a new empty
// one, its path set for :w.
func TestOpenCommand(t *testing.T) {
	a := pickerDir(t, map[string]string{"a.go": "x"})
	typeKeys(a, ":o a.go")
	enter(a)
	require.Equal(t, "x", a.buf.String())

	for _, cmd := range []string{"open", "e", "edit"} {
		typeKeys(a, ":"+cmd+" new.go")
		enter(a)
		require.Equal(t, "new.go", a.path, ":%s", cmd)
		require.Equal(t, "", a.buf.String(), ":%s", cmd)
	}

	typeKeys(a, ":o")
	enter(a)
	require.True(t, a.msg.err, "no name")
}

// space f searches the workspace root, found up from cwd; space F only
// cwd. Picked from the root, a file under cwd opens by its cwd-relative
// path, the way it would be typed.
func TestFilePickerRoots(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	for _, f := range []string{".git/HEAD", "top.go", "sub/in.go"} {
		require.NoError(t, os.MkdirAll(filepath.Dir(f), 0o755))
		require.NoError(t, os.WriteFile(f, []byte("x"), 0o644))
	}
	t.Chdir(filepath.Join(root, "sub"))
	a := &App{buf: text.New(nil)}

	typeKeys(a, " F")
	require.Equal(t, 1, a.picker.Total(), "cwd: in.go only")
	pressKey(a, tcell.KeyEscape)

	typeKeys(a, " f")
	require.Equal(t, 2, a.picker.Total(), "the root: top.go and sub/in.go")
	typeKeys(a, "in")
	pressKey(a, tcell.KeyEnter)
	require.Equal(t, "in.go", a.path)
}

// The explorer: Enter on a folder goes into it, on "../" goes up, on a
// file opens it. space e starts at the workspace root, space E at the
// buffer's folder.
func TestExplorer(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	for _, f := range []string{".git/HEAD", "top.go", "sub/in.go"} {
		require.NoError(t, os.MkdirAll(filepath.Dir(f), 0o755))
		require.NoError(t, os.WriteFile(f, []byte("x"), 0o644))
	}
	a := &App{buf: text.New(nil)}
	texts := func() []string {
		var out []string
		for _, m := range a.picker.Matches() {
			out = append(out, m.Text)
		}
		return out
	}

	typeKeys(a, " e")
	require.Equal(t, []string{"../", "sub/", "top.go"}, texts())

	typeKeys(a, "sub/")
	pressKey(a, tcell.KeyEnter)
	require.NotNil(t, a.picker, "went into sub/, still open")
	require.Equal(t, []string{"../", "in.go"}, texts())

	pressKey(a, tcell.KeyEnter) // "../"
	require.Equal(t, []string{"../", "sub/", "top.go"}, texts(), "back up")

	typeKeys(a, "top")
	pressKey(a, tcell.KeyEnter)
	require.Nil(t, a.picker)
	require.Equal(t, "top.go", a.path, "relative to cwd")

	// E from sub/in.go lists sub/
	typeKeys(a, ":o sub/in.go")
	enter(a)
	typeKeys(a, " E")
	require.Equal(t, []string{"../", "in.go"}, texts())
	require.Equal(t, "sub", a.picker.Root)
}

// space E on a scratch buffer opens cwd and says so, like Helix.
func TestExplorerScratch(t *testing.T) {
	a := pickerDir(t, map[string]string{"a.go": ""})
	typeKeys(a, " E")
	require.NotNil(t, a.picker)
	require.Equal(t, ".", a.picker.Root)
	require.True(t, a.msg.err)
}
