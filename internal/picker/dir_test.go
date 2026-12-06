package picker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// mkTree creates files (and their folders) under root; a name ending in
// "/" is an empty folder.
func mkTree(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, n := range names {
		path := filepath.Join(root, n)
		if IsDir(n) {
			require.NoError(t, os.MkdirAll(path, 0o755))
			continue
		}
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte("x"), 0o644))
	}
}

// The workspace is the nearest folder up holding a marker; with none
// anywhere up, the folder itself. A marker may be a file: a worktree's
// .git is one.
func TestWorkspace(t *testing.T) {
	root := t.TempDir()
	mkTree(t, root, "proj/.git/", "proj/internal/text/", "wt/.git", "wt/sub/", "jj/.jj/", "jj/a/")

	cases := []struct{ from, want string }{
		{"proj", "proj"},
		{"proj/internal/text", "proj"},
		{"wt/sub", "wt"},
		{"jj/a", "jj"},
	}
	for _, c := range cases {
		require.Equal(t, filepath.Join(root, c.want), Workspace(filepath.Join(root, c.from)), c.from)
	}

	// relative in, absolute out
	t.Chdir(filepath.Join(root, "proj/internal"))
	require.Equal(t, filepath.Join(root, "proj"), Workspace("."))
}

// One level, like Helix's explorer: "../" first, folders with "/" before
// files, each sorted; hidden entries skipped; a symlink to a folder is a
// folder.
func TestDir(t *testing.T) {
	root := t.TempDir()
	mkTree(t, root, "b.go", "a.go", "zdir/x", "adir/", ".git/", ".env")
	require.NoError(t, os.Symlink(filepath.Join(root, "zdir"), filepath.Join(root, "link")))

	got, err := Dir(root)
	require.NoError(t, err)
	require.Equal(t, []string{"../", "adir/", "link/", "zdir/", "a.go", "b.go"}, got)

	got, err = Dir("/")
	require.NoError(t, err)
	require.NotContains(t, got, "../", "the filesystem root has no parent")

	_, err = Dir(filepath.Join(root, "missing"))
	require.Error(t, err)
}

// A folder's preview is its listing, without "../"; an empty one is a
// note.
func TestPreviewDir(t *testing.T) {
	root := t.TempDir()
	mkTree(t, root, "full/sub/", "full/a.go", "empty/")

	p := New(root, []string{"empty/", "full/"})
	require.Equal(t, Preview{Note: "<empty folder>"}, p.Preview())
	p.Move(1)
	require.Equal(t, Preview{Lines: []string{"sub/", "a.go"}, Dir: true}, p.Preview())
}
