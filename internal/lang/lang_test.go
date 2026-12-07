package lang

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDetect(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"main.go", "go"},
		{"internal/text/buffer.go", "go"},
		{"go.mod", "go"},
		{"src/Editor.zig", "zig"},
		{"x.c", "c"},
		{"x.h", "c"},
		{"README.md", "markdown"},
		{"ao.toml", "toml"},
		{"Makefile", "make"},
		// the extension's case doesn't matter
		{"MAIN.GO", "go"},
		// no extension, an unknown one, a scratch buffer: no language
		{"LICENSE", ""},
		{"x.unknown", ""},
		{"", ""},
	}
	for _, c := range cases {
		require.Equal(t, c.want, Detect(c.path).Name, c.path)
	}
}

// Every known language has an icon: the statusline shows it.
func TestIcons(t *testing.T) {
	for _, l := range byExt {
		require.NotZero(t, l.Icon, l.Name)
	}
	for _, l := range byName {
		require.NotZero(t, l.Icon, l.Name)
	}
}

func TestDetectNasm(t *testing.T) {
	require.Equal(t, "nasm", Detect("boot.asm").Name)
	require.Equal(t, "nasm", Detect("x/prog.NASM").Name)
}
