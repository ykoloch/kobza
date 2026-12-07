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

// A filter narrows the tree to the files that match, with the folders
// leading to them, all open, in the tree's usual order; folders that lead
// nowhere are gone, closed ones included.
func TestFilterNarrows(t *testing.T) {
	root := project(t, "cmd/main.go", "cmd/util/strings.go", "docs/readme.md", "lib/x.go", "go.mod")
	tr := New(root)

	tr.StartFilter()
	for _, r := range "main" {
		tr.FilterType(r)
	}

	require.Equal(t, []string{"cmd/", "  main.go"}, names(tr))
}

// The query matches the whole path, so the folder's name helps find a file.
func TestFilterMatchesPath(t *testing.T) {
	root := project(t, "cmd/main.go", "lib/main.go", "lib/other.go")
	tr := New(root)

	tr.StartFilter()
	for _, r := range "libmain" {
		tr.FilterType(r)
	}

	require.Equal(t, []string{"lib/", "  main.go"}, names(tr))
}

// Rows carry the indices of the matched runes of the file's name, for the
// highlight; runes matched in folder names aren't the file's to show.
func TestFilterMatchIndices(t *testing.T) {
	root := project(t, "src/parser.go")
	tr := New(root)

	tr.StartFilter()
	for _, r := range "sprs" { // s from src, p-r-s of parser
		tr.FilterType(r)
	}

	rows := tr.Rows()
	require.Len(t, rows, 2)
	require.Nil(t, rows[0].Match, "a folder isn't highlighted")
	require.Equal(t, []int{0, 2, 3}, rows[1].Match) // p, r, s of "parser"
}

// The cursor goes to the best match, not the first row.
func TestFilterCursorOnBest(t *testing.T) {
	root := project(t, "a/xxmainxx.go", "z/main.go")
	tr := New(root)

	tr.StartFilter()
	for _, r := range "main.go" {
		tr.FilterType(r)
	}

	r, ok := tr.Selected()
	require.True(t, ok)
	require.Equal(t, "main.go", r.Name)
	require.Equal(t, filepath.Join(root, "z", "main.go"), r.Path)
}

// Backspace searches everything again; on an empty query it closes the
// filter and the whole tree is back.
func TestFilterBackspace(t *testing.T) {
	root := project(t, "a.go", "b.txt")
	tr := New(root)

	tr.StartFilter()
	tr.FilterType('g')
	tr.FilterType('o')
	require.Equal(t, []string{"a.go"}, names(tr))

	tr.FilterBackspace()
	tr.FilterBackspace()
	require.Equal(t, []string{"a.go", "b.txt"}, names(tr), "an empty query shows every file")
	require.True(t, tr.FilterActive())

	tr.FilterBackspace()
	require.False(t, tr.FilterActive())
	require.Equal(t, []string{"a.go", "b.txt"}, names(tr))
}

// Accepting stops the typing but keeps the narrowed tree; typing is
// ignored then, and / goes back to it.
func TestFilterAccept(t *testing.T) {
	root := project(t, "a.go", "b.txt")
	tr := New(root)
	tr.StartFilter()
	tr.FilterType('g')

	tr.AcceptFilter()
	require.False(t, tr.Filtering())
	require.True(t, tr.FilterActive())

	tr.FilterType('x')
	require.Equal(t, "g", tr.Query(), "not typing: ignored")

	tr.EditFilter()
	tr.FilterType('o')
	require.Equal(t, "go", tr.Query())
}

// Clearing brings the tree back as it was, the cursor kept on the row it
// stood on, even one that was inside a closed folder.
func TestFilterClearKeepsCursorPath(t *testing.T) {
	root := project(t, "a/deep.go", "b.go")
	tr := New(root)

	tr.StartFilter()
	for _, r := range "deep" {
		tr.FilterType(r)
	}
	tr.AcceptFilter()
	sel, _ := tr.Selected()
	require.Equal(t, "deep.go", sel.Name)

	tr.ClearFilter()
	require.False(t, tr.FilterActive())
	require.Equal(t, []string{"a/", "b.go"}, names(tr), "folders are as closed as before")
}

// No file matches: no rows, nothing selected, and the filter still works.
func TestFilterNothing(t *testing.T) {
	root := project(t, "a.go")
	tr := New(root)
	tr.StartFilter()
	tr.FilterType('z')
	require.Empty(t, tr.Rows())
	_, ok := tr.Selected()
	require.False(t, ok)
}

// Folders can't be opened or closed in a filtered tree: they're all open.
func TestFilterIgnoresToggle(t *testing.T) {
	root := project(t, "a/x.go")
	tr := New(root)
	tr.StartFilter()
	tr.FilterType('x')
	tr.Move(-5)
	tr.Toggle()
	require.Equal(t, []string{"a/", "  x.go"}, names(tr))
}
