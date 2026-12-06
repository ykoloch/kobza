package vcs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// repo makes dir/.git with HEAD holding head and returns dir.
func repo(t *testing.T, head string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte(head), 0o644))
	return dir
}

func TestBranch(t *testing.T) {
	require.Equal(t, "main", Branch(repo(t, "ref: refs/heads/main\n")), "branch")
	require.Equal(t, "feat/x", Branch(repo(t, "ref: refs/heads/feat/x\n")), "slash in the name")

	// detached HEAD: the commit, shortened to 8 like Helix
	detached := repo(t, "0123456789abcdef0123456789abcdef01234567\n")
	require.Equal(t, "01234567", Branch(detached), "detached")
}

// A file deep inside the repository still finds its .git by walking up.
func TestBranchFromSubdir(t *testing.T) {
	dir := repo(t, "ref: refs/heads/develop\n")
	sub := filepath.Join(dir, "internal", "text")
	require.NoError(t, os.MkdirAll(sub, 0o755))
	require.Equal(t, "develop", Branch(sub))
}

// A worktree's .git is a file pointing at the real git dir.
func TestBranchWorktree(t *testing.T) {
	main := repo(t, "ref: refs/heads/main\n")
	gitDir := filepath.Join(main, ".git", "worktrees", "wt")
	require.NoError(t, os.MkdirAll(gitDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/wip\n"), 0o644))

	wt := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+gitDir+"\n"), 0o644))
	require.Equal(t, "wip", Branch(wt))
}

func TestBranchOutsideRepo(t *testing.T) {
	require.Equal(t, "", Branch(t.TempDir()))
	require.Equal(t, "", Branch(filepath.Join(t.TempDir(), "no", "such", "dir")))
}
