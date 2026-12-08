package vcs

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// git runs git in dir, with no user config around to change its answers.
func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

func TestBaseAndStamp(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	sub := filepath.Join(dir, "pkg")
	require.NoError(t, os.Mkdir(sub, 0o755))
	file := filepath.Join(sub, "a.txt")
	require.NoError(t, os.WriteFile(file, []byte("one\n"), 0o644))

	_, ok := Base(file)
	require.False(t, ok, "untracked: git doesn't know it")

	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "first")
	before := Stamp(file)
	require.NotEmpty(t, before)
	require.Equal(t, before, Stamp(file), "nothing happened: same stamp")

	got, ok := Base(file)
	require.True(t, ok)
	require.Equal(t, "one\n", string(got))

	// the working copy changes; the base is still the commit's
	require.NoError(t, os.WriteFile(file, []byte("one\ntwo\n"), 0o644))
	got, _ = Base(file)
	require.Equal(t, "one\n", string(got))
	require.Equal(t, before, Stamp(file), "editing a file isn't a new commit")

	// a commit made elsewhere moves the stamp, and the base follows
	git(t, dir, "commit", "-q", "-a", "-m", "second")
	require.NotEqual(t, before, Stamp(file), "a commit changes the stamp")
	got, _ = Base(file)
	require.Equal(t, "one\ntwo\n", string(got))

	// a soft reset moves the branch but touches neither HEAD nor the index
	after := Stamp(file)
	git(t, dir, "reset", "-q", "--soft", "HEAD~1")
	require.NotEqual(t, after, Stamp(file), "the branch's ref is part of the stamp")

	_, ok = Base(filepath.Join(t.TempDir(), "x.txt"))
	require.False(t, ok, "outside a repository")
	require.Equal(t, "", Stamp(filepath.Join(t.TempDir(), "x.txt")))
}
