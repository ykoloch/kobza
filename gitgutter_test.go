package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/vcs"
)

// repoWith makes a git repository holding one committed file and returns
// the file's path.
func repoWith(t *testing.T, content string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	run("init", "-q")
	file := filepath.Join(dir, "f.txt")
	require.NoError(t, os.WriteFile(file, []byte(content), 0o644))
	run("add", ".")
	run("commit", "-q", "-m", "first")
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return file
}

// The gutter's marks follow the buffer against the last commit: an edit
// shows at once, and undoing it clears the mark.
func TestGitMarksFollowEdits(t *testing.T) {
	file := repoWith(t, "one\ntwo\nthree\nfour\n")
	a := &App{buf: text.New([]byte("one\ntwo\nthree\nfour\n")), path: file}
	a.git.refresh(a.buf, a.path)
	require.Empty(t, a.git.marks, "as committed")

	typeKeys(a, "jccTWO\x1b") // line 1 changed
	a.git.refresh(a.buf, a.path)
	require.Equal(t, map[int]vcs.Kind{1: vcs.Modified}, a.git.marks)

	typeKeys(a, "ggOnew\x1b") // a line above it
	a.git.refresh(a.buf, a.path)
	require.Equal(t, vcs.Added, a.git.marks[0])
	require.Equal(t, vcs.Modified, a.git.marks[2])

	typeKeys(a, "uu")
	a.git.refresh(a.buf, a.path)
	require.Empty(t, a.git.marks, "undone back to the commit")
}

// A file git doesn't know, or a scratch buffer, has no marks, and a text
// over the limit isn't diffed.
func TestGitMarksNeedACommittedFile(t *testing.T) {
	a := &App{buf: text.New([]byte("x\n")), path: filepath.Join(t.TempDir(), "new.txt")}
	a.git.refresh(a.buf, a.path)
	require.Nil(t, a.git.marks)

	a = &App{buf: text.New([]byte("x\n"))}
	a.git.refresh(a.buf, "")
	require.Nil(t, a.git.marks)
}

// ]g selects the next change's lines and [g the previous one; past the
// last one the cursor stays; ]G and [G go to the ends.
func TestGotoChange(t *testing.T) {
	file := repoWith(t, "a\nb\nc\nd\ne\nf\ng\n")
	a := &App{buf: text.New([]byte("a\nB\nc\nd\ne\nF\nG\ng\n")), path: file}
	// hunks: line 1 modified; lines 5-6 modified
	a.git.refresh(a.buf, a.path)
	require.Len(t, a.git.hunks, 2)

	typeKeys(a, "]g")
	require.Equal(t, text.Range{Anchor: 2, Head: 4}, a.sel.Primary(), "line 1, whole")
	typeKeys(a, "]g")
	require.Equal(t, text.Range{Anchor: 10, Head: 14}, a.sel.Primary(), "lines 5 and 6")
	typeKeys(a, "]g")
	require.Equal(t, text.Range{Anchor: 10, Head: 14}, a.sel.Primary(), "no change after: stays")

	typeKeys(a, "[g")
	require.Equal(t, text.Range{Anchor: 4, Head: 2}, a.sel.Primary(), "back, facing backwards")
	typeKeys(a, "[g")
	require.Equal(t, text.Range{Anchor: 4, Head: 2}, a.sel.Primary(), "nothing before: stays")

	typeKeys(a, "]G")
	require.Equal(t, 10, a.sel.Primary().From())
	typeKeys(a, "[G")
	require.Equal(t, 2, a.sel.Primary().From())

	typeKeys(a, "2]g") // a count moves that many changes
	require.Equal(t, 10, a.sel.Primary().From())
}

// A commit made elsewhere, in another terminal, shows on the next frame:
// the lines the commit took in are no longer changes.
func TestGitBaseFollowsACommitMadeElsewhere(t *testing.T) {
	file := repoWith(t, "a\nb\n")
	a := &App{buf: text.New([]byte("a\nB\n")), path: file}
	a.git.refresh(a.buf, a.path)
	require.NotEmpty(t, a.git.marks)

	require.NoError(t, os.WriteFile(file, []byte("a\nB\n"), 0o644))
	for _, args := range [][]string{{"commit", "-q", "-a", "-m", "second"}} {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = filepath.Dir(file)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	a.git.refresh(a.buf, a.path)
	require.Empty(t, a.git.marks)
}
