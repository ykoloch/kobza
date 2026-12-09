package vcs

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseStatus(t *testing.T) {
	out := []byte(" M a.go\x00A  b.go\x00?? c.go\x00 D d.go\x00R  new.go\x00old.go\x00UU e.go\x00AA f.go\x00MM g.go\x00D  h.go\x00")
	got := parseStatus(out, "/r")
	want := []Change{
		{Kind: FileChanged, Path: "/r/a.go"},
		{Kind: FileAdded, Path: "/r/b.go"},
		{Kind: FileUntracked, Path: "/r/c.go"},
		{Kind: FileDeleted, Path: "/r/d.go"},
		{Kind: FileRenamed, Path: "/r/new.go", From: "/r/old.go"},
		{Kind: FileConflict, Path: "/r/e.go"},
		{Kind: FileConflict, Path: "/r/f.go"},
		{Kind: FileChanged, Path: "/r/g.go"},
		{Kind: FileDeleted, Path: "/r/h.go"},
	}
	require.Equal(t, want, got)
	require.Empty(t, parseStatus(nil, "/r"))
}

// Status runs from a subfolder yet lists the whole repository, with
// absolute paths, and a name with a space or non-ASCII letters is not mangled.
func TestStatusInARealRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	write := func(name, s string) {
		p := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(s), 0o644))
	}
	write("keep.txt", "k\n")
	write("edit.txt", "e\n")
	write("gone.txt", "g\n")
	write("old name.txt", "renamed content, long enough to be detected\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "first")

	write("edit.txt", "e2\n")
	require.NoError(t, os.Remove(filepath.Join(dir, "gone.txt")))
	git(t, dir, "mv", "old name.txt", "новое имя.txt")
	write("sub/new.txt", "n\n")
	write("staged.txt", "s\n")
	git(t, dir, "add", "staged.txt")

	got, err := Status(filepath.Join(dir, "sub"))
	require.NoError(t, err)
	sort.Slice(got, func(i, j int) bool { return got[i].Path < got[j].Path })
	byName := map[string]Change{}
	for _, c := range got {
		rel, _ := filepath.Rel(dir, c.Path)
		byName[rel] = c
	}
	require.Equal(t, FileChanged, byName["edit.txt"].Kind)
	require.Equal(t, FileDeleted, byName["gone.txt"].Kind)
	require.Equal(t, FileAdded, byName["staged.txt"].Kind)
	require.Equal(t, FileUntracked, byName["sub/new.txt"].Kind)
	require.Equal(t, FileRenamed, byName["новое имя.txt"].Kind)
	require.Equal(t, filepath.Join(dir, "old name.txt"), byName["новое имя.txt"].From)
	require.NotContains(t, byName, "keep.txt")

	_, err = Status(t.TempDir())
	require.Error(t, err, "not a repository")
}

// A repository reached through a link is listed under the link's name, the
// way the editor's own working folder is spelled: git itself reports the
// real path, which on macOS is /private/var for every temp folder, and the
// files would not be inside the folder that was asked about.
func TestStatusKeepsTheFoldersSpelling(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	real := t.TempDir()
	git(t, real, "init", "-q")
	require.NoError(t, os.MkdirAll(filepath.Join(real, "sub"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(real, "sub", "new.txt"), []byte("n\n"), 0o644))
	link := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(real, link))

	for _, from := range []string{link, filepath.Join(link, "sub")} {
		got, err := Status(from)
		require.NoError(t, err)
		require.Len(t, got, 1)
		require.Equal(t, filepath.Join(link, "sub", "new.txt"), got[0].Path, "from %s", from)
	}
}
