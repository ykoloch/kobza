package tree

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// project makes files (a trailing "/" makes an empty folder) under a temp
// root and returns the root.
func project(t *testing.T, paths ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, p := range paths {
		full := filepath.Join(root, p)
		if p[len(p)-1] == '/' {
			require.NoError(t, os.MkdirAll(full, 0o755))
			continue
		}
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, nil, 0o644))
	}
	return root
}

// names reads the visible rows as indented names, folders with a "/":
// the tree's shape at a glance.
func names(t *Tree) []string {
	var out []string
	for _, r := range t.Rows() {
		s := ""
		for range r.Depth {
			s += "  "
		}
		s += r.Name
		if r.Dir {
			s += "/"
		}
		out = append(out, s)
	}
	return out
}

// Fresh, every folder is closed: one level of the root, folders first,
// each group by name; hidden entries don't show.
func TestNew(t *testing.T) {
	root := project(t, "b.go", "a.go", "zz/x.go", "cmd/", ".git/HEAD", ".env")
	tr := New(root)
	require.Equal(t, []string{"cmd/", "zz/", "a.go", "b.go"}, names(tr))
	require.Zero(t, tr.Cursor())
}

// Expand puts a folder's entries right under it, one level deeper; Toggle
// on an open folder takes them away. On a file both do nothing.
func TestExpandToggle(t *testing.T) {
	root := project(t, "a/x.go", "a/b/y.go", "top.go")
	tr := New(root)

	tr.Expand() // a/
	require.Equal(t, []string{"a/", "  b/", "  x.go", "top.go"}, names(tr))
	require.True(t, tr.Rows()[0].Open)

	tr.Move(1)
	tr.Expand() // a/b/
	require.Equal(t, []string{"a/", "  b/", "    y.go", "  x.go", "top.go"}, names(tr))

	tr.Move(-1)
	tr.Toggle() // close a/: b/ stays open inside, hidden
	require.Equal(t, []string{"a/", "top.go"}, names(tr))
	tr.Toggle()
	require.Equal(t, []string{"a/", "  b/", "    y.go", "  x.go", "top.go"}, names(tr), "b/ remembered")

	tr.Move(10) // top.go, the last row
	require.Equal(t, 4, tr.Cursor(), "Move stops at the end")
	tr.Toggle()
	tr.Expand()
	require.Len(t, tr.Rows(), 5, "a file has nothing to open")
}

// Collapse closes an open folder; inside one it goes up to the parent's
// row; at the top level it stays put.
func TestCollapse(t *testing.T) {
	root := project(t, "a/x.go", "top.go")
	tr := New(root)
	tr.Expand()
	tr.Move(1) // x.go
	tr.Collapse()
	require.Equal(t, 0, tr.Cursor(), "up to a/")
	require.Len(t, tr.Rows(), 3, "a/ still open")

	tr.Collapse()
	require.Equal(t, []string{"a/", "top.go"}, names(tr))

	tr.Collapse()
	require.Equal(t, 0, tr.Cursor(), "top level: nowhere to go")
}

// Reveal opens the folders down to a file and puts the cursor on it;
// a path outside the root, or the root itself, isn't a row.
func TestReveal(t *testing.T) {
	root := project(t, "a/b/deep.go", "a/x.go", "top.go")
	tr := New(root)

	require.True(t, tr.Reveal(filepath.Join(root, "a/b/deep.go")))
	require.Equal(t, []string{"a/", "  b/", "    deep.go", "  x.go", "top.go"}, names(tr))
	require.Equal(t, 2, tr.Cursor())

	require.False(t, tr.Reveal(filepath.Dir(root)))
	require.False(t, tr.Reveal(root))
	require.False(t, tr.Reveal(filepath.Join(root, "a/missing.go")))
}

// A relative path is resolved against cwd, the way a buffer's path is
// stored.
func TestRevealRelative(t *testing.T) {
	root := project(t, "a/x.go")
	t.Chdir(root)
	tr := New(".")
	require.True(t, tr.Reveal("a/x.go"))
	require.Equal(t, 1, tr.Cursor())
}

// Refresh picks up files made since, and the cursor stays on its row
// though rows above it moved.
func TestRefresh(t *testing.T) {
	root := project(t, "b.go", "c.go")
	tr := New(root)
	tr.Move(1) // c.go

	require.NoError(t, os.WriteFile(filepath.Join(root, "a.go"), nil, 0o644))
	tr.Refresh()
	require.Equal(t, []string{"a.go", "b.go", "c.go"}, names(tr))
	require.Equal(t, 2, tr.Cursor(), "still on c.go")

	// the cursor's file gone: the cursor stays in range
	require.NoError(t, os.Remove(filepath.Join(root, "c.go")))
	tr.Refresh()
	require.Equal(t, 1, tr.Cursor())
}

// An empty folder is an empty tree: nothing selected, moves are safe.
func TestEmpty(t *testing.T) {
	tr := New(t.TempDir())
	_, ok := tr.Selected()
	require.False(t, ok)
	tr.Move(1)
	tr.Move(-1)
	tr.Expand()
	tr.Collapse()
	require.Zero(t, tr.Cursor())
}
