package search

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

// Smart case: all lowercase ignores case, a capital the user typed
// doesn't; an escape like \S isn't a capital.
func TestSmartCase(t *testing.T) {
	re, _ := Compile("foo")
	require.True(t, re.MatchString("FOO"))
	re, _ = Compile("Foo")
	require.False(t, re.MatchString("foo"))
	re, _ = Compile(`a\S`)
	require.True(t, re.MatchString("Ab"), `\S is not a capital`)
	re, _ = Compile(`^x$`)
	require.True(t, re.MatchString("a\nx\nb"), "multi-line")
}

// Forward goes to the next match at or after from and wraps round the
// end; backward to the nearest one that starts before from.
func TestFind(t *testing.T) {
	data := []byte("ab ab ab")
	re, _ := Compile("ab")

	s, e, ok := Find(data, re, 1, true)
	require.True(t, ok)
	require.Equal(t, []int{3, 5}, []int{s, e})
	s, _, _ = Find(data, re, 6, true)
	require.Equal(t, 6, s)
	s, _, _ = Find(data, re, 7, true)
	require.Equal(t, 0, s, "wrapped")

	s, _, _ = Find(data, re, 6, false)
	require.Equal(t, 3, s)
	s, _, _ = Find(data, re, 0, false)
	require.Equal(t, 6, s, "wrapped backwards")

	_, _, ok = Find(data, mustCompile("zz"), 0, true)
	require.False(t, ok)
	_, _, ok = Find(data, mustCompile("x*"), 0, true)
	require.False(t, ok, "only empty matches")
}

func TestProject(t *testing.T) {
	root := t.TempDir()
	write := func(name, content string) {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0o644))
	}
	write("a.go", "x\nfunc Foo() {}\r\n")
	write("sub/b.txt", "foo bar\nnope\nfoo again")
	write("bin", "foo\x00foo")

	re, _ := Compile("foo")
	hits := Project(root, []string{"a.go", "sub/b.txt", "bin", "gone"}, re)
	require.Equal(t, []Hit{
		{"a.go", 1, 5, "func Foo() {}"},
		{"sub/b.txt", 0, 0, "foo bar"},
		{"sub/b.txt", 2, 0, "foo again"},
	}, hits, "binary and missing files are skipped, CRLF trimmed")
}

func mustCompile(p string) *regexp.Regexp { return regexp.MustCompile(p) }
