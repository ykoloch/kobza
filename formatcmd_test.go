package main

import (
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/config"
)

func fmtApp(t *testing.T, content string) *App {
	t.Helper()
	a := bufDir(t, map[string]string{"x.go": content})
	a.cfg = config.Default()
	run(a, "o x.go")
	return a
}

func needGofmt(t *testing.T) {
	if _, err := exec.LookPath("gofmt"); err != nil {
		t.Skip("no gofmt")
	}
}

// :w formats Go with gofmt first, then writes the formatted text; one u
// brings the unformatted text back.
func TestWriteFormats(t *testing.T) {
	needGofmt(t)
	a := fmtApp(t, "package p\nfunc  f( ){}\n")
	run(a, "w")
	got, _ := os.ReadFile("x.go")
	require.Equal(t, "package p\n\nfunc f() {}\n", string(got))
	require.Equal(t, string(got), a.buf.String(), "the buffer too")
	require.False(t, a.modified())

	typeKeys(a, "u")
	require.Equal(t, "package p\nfunc  f( ){}\n", a.buf.String())
}

// auto-format off: written as it is. :format formats on demand.
func TestAutoFormatOff(t *testing.T) {
	needGofmt(t)
	a := fmtApp(t, "package p\nfunc  f( ){}\n")
	a.cfg.Editor.AutoFormat = false
	run(a, "w")
	got, _ := os.ReadFile("x.go")
	require.Equal(t, "package p\nfunc  f( ){}\n", string(got))

	run(a, "fmt")
	require.Equal(t, "formatted", a.msg.text)
	require.Equal(t, "package p\n\nfunc f() {}\n", a.buf.String())
	run(a, "format")
	require.Equal(t, "already formatted", a.msg.text)
}

// A broken file is still written, with the formatter's complaint shown.
func TestFormatFailureStillWrites(t *testing.T) {
	needGofmt(t)
	a := fmtApp(t, "package p\nfunc {\n")
	run(a, "w")
	got, _ := os.ReadFile("x.go")
	require.Equal(t, "package p\nfunc {\n", string(got))
	require.True(t, a.msg.err)
	require.Contains(t, a.msg.text, "not formatted")
}

// A formatter named in the config wins over the built-in one.
func TestConfiguredFormatter(t *testing.T) {
	a := fmtApp(t, "abc\n")
	a.cfg.Languages = []config.Language{{Name: "go"}}
	a.cfg.Languages[0].Formatter.Command = "tr"
	a.cfg.Languages[0].Formatter.Args = []string{"a-z", "A-Z"}
	run(a, "fmt")
	require.Equal(t, "ABC\n", a.buf.String())
}

// Only the stretch that changed is replaced: a cursor after it moves with
// the text, one before it stays.
func TestSetContentKeepsCursors(t *testing.T) {
	a := newText("aa bb cc")
	a.sel = cursorAt(7)
	a.setContent([]byte("aa BBBB cc"))
	require.Equal(t, 9, a.sel.Primary().Anchor, "after the change: shifted by 2")
	a.sel = cursorAt(1)
	a.setContent([]byte("aa bb cc"))
	require.Equal(t, 1, a.sel.Primary().Anchor)
	a.sel = cursorAt(4)
	a.setContent([]byte("aa  cc"))
	require.Equal(t, 3, a.sel.Primary().Anchor, "inside what was cut: to the cut")
}

// A language nothing formats isn't an error.
func TestFormatNothing(t *testing.T) {
	a := bufDir(t, map[string]string{"n.asm": "x"})
	a.cfg = config.Default()
	run(a, "o n.asm")
	run(a, "fmt")
	require.False(t, a.msg.err)
}
