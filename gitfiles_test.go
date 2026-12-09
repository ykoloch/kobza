package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// space g lists what git says changed, one row per file with what
// happened to it, and Enter opens the file.
func TestChangedFilePicker(t *testing.T) {
	file := repoWith(t, "one\n")
	dir := filepath.Dir(file)
	t.Chdir(dir)
	a := &App{buf: text.New(nil)}

	typeKeys(a, " g")
	require.Nil(t, a.picker)
	require.Equal(t, "no changed files", a.msg.text)

	require.NoError(t, os.WriteFile(file, []byte("one\ntwo\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "new.txt"), []byte("n\n"), 0o644))
	typeKeys(a, " g")
	require.NotNil(t, a.picker)
	require.Contains(t, a.picker.Header, "change")
	var rows []string
	for _, m := range a.picker.Matches() {
		rows = append(rows, m.Text)
	}
	require.Equal(t, []string{"~ modified   f.txt", "+ untracked  new.txt"}, rows)

	typeKeys(a, "new") // the query narrows it
	pressKey(a, tcell.KeyEnter)
	require.Nil(t, a.picker)
	require.Equal(t, "new.txt", a.path)
	require.Equal(t, "n\n", a.buf.String())
}

// A deleted file is listed but can't be opened: Enter says so and leaves
// the buffer alone.
func TestChangedFilePickerDeletedFile(t *testing.T) {
	file := repoWith(t, "one\n")
	t.Chdir(filepath.Dir(file))
	require.NoError(t, os.Remove(file))
	a := &App{buf: text.New([]byte("keep"))}

	typeKeys(a, " g")
	require.Len(t, a.picker.Matches(), 1)
	require.Contains(t, a.picker.Matches()[0].Text, "- deleted")
	require.Equal(t, "<deleted>", a.picker.Preview().Note)
	pressKey(a, tcell.KeyEnter)
	require.True(t, a.msg.err)
	require.Contains(t, a.msg.text, "deleted")
	require.Equal(t, "keep", a.buf.String())
}

func TestChangedFilePickerOutsideARepository(t *testing.T) {
	t.Chdir(t.TempDir())
	a := &App{buf: text.New(nil)}
	typeKeys(a, " g")
	require.Nil(t, a.picker)
	require.True(t, a.msg.err)
	require.Equal(t, "not a git repository", a.msg.text)
}
