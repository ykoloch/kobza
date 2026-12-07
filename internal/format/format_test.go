package format

import (
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRun(t *testing.T) {
	out, err := Run([]string{"tr", "a-z", "A-Z"}, "x.txt", []byte("abc"))
	require.NoError(t, err)
	require.Equal(t, "ABC", string(out))

	// {file} reaches the formatter
	out, err = Run([]string{"sh", "-c", "echo $0", "{file}"}, "dir/x.go", nil)
	require.NoError(t, err)
	require.Equal(t, "dir/x.go\n", string(out))

	_, err = Run([]string{"sh", "-c", "echo bad syntax >&2; exit 2"}, "x", nil)
	require.EqualError(t, err, "bad syntax")
	_, err = Run([]string{"no-such-formatter-xyz"}, "x", nil)
	require.Error(t, err)
}

func TestBuiltinGofmt(t *testing.T) {
	if _, err := exec.LookPath("gofmt"); err != nil {
		t.Skip("no gofmt")
	}
	argv, ok := Builtin("go")
	require.True(t, ok)
	out, err := Run(argv, "x.go", []byte("package p\nfunc  f( ){}\n"))
	require.NoError(t, err)
	require.Equal(t, "package p\n\nfunc f() {}\n", string(out))

	_, ok = Builtin("nasm")
	require.False(t, ok)
}
