package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/config"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
)

// enter feeds Enter and returns whether handleKey asked to quit.
func enter(a *App) bool {
	return a.handleKey(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
}

// In the command line keys are text: j, d and digits land in a.cmdline,
// the buffer, the selection and the count stay untouched.
func TestTypeInCommandLine(t *testing.T) {
	a := &App{buf: text.New([]byte("foo bar"))}
	typeKeys(a, ":jd3")
	require.Equal(t, mode.Command, a.mode)
	require.Equal(t, "jd3", a.cmdline, "the colon is not part of it")
	require.Equal(t, "foo bar", a.buf.String())
	require.Equal(t, text.Range{}, a.sel.Primary())
	require.Zero(t, a.count)
}

// Backspace cuts a whole rune: "ё" is 2 bytes, both go. On an empty
// line it closes the command line.
func TestBackspaceInCommandLine(t *testing.T) {
	a := &App{buf: text.New(nil)}
	typeKeys(a, ":wё")

	pressKey(a, tcell.KeyBackspace2)
	require.Equal(t, "w", a.cmdline)
	pressKey(a, tcell.KeyBackspace)
	require.Equal(t, "", a.cmdline)
	require.Equal(t, mode.Command, a.mode, "emptied, still open")

	pressKey(a, tcell.KeyBackspace2)
	require.Equal(t, mode.Normal, a.mode, "backspace on empty closes it")
}

// Esc drops what was typed: the next ':' starts from an empty line.
func TestEscClearsCommandLine(t *testing.T) {
	a := &App{buf: text.New(nil)}
	typeKeys(a, ":wq")
	pressKey(a, tcell.KeyEscape)
	require.Equal(t, mode.Normal, a.mode)

	typeKeys(a, ":")
	require.Equal(t, "", a.cmdline)
}

// q is no longer a normal-mode key: quitting takes :q (or :quit, :q!).
// An untouched buffer quits right away.
func TestQuit(t *testing.T) {
	a := &App{buf: text.New(nil)}
	require.False(t, a.handleKey(tcell.NewEventKey(tcell.KeyRune, 'q', tcell.ModNone)), "bare q")

	for _, cmd := range []string{"q", "quit", "q!", "quit!", " q "} {
		a := &App{buf: text.New(nil)}
		typeKeys(a, ":"+cmd)
		require.True(t, enter(a), ":%s", cmd)
	}
}

// Enter runs the line and closes it: back to normal, line emptied.
// :w writes the buffer to a.path and reports Helix-style: lines are
// counted by '\n', bytes by len.
func TestWrite(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	path := filepath.Join(dir, "a.txt")
	a := &App{buf: text.New([]byte("привет\nb\n")), path: path}
	typeKeys(a, ":w")
	require.False(t, enter(a), ":w doesn't quit")

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "привет\nb\n", string(got))
	require.Equal(t, mode.Normal, a.mode)
	require.Equal(t, "", a.cmdline)
	// привет is 12 bytes: 12 + \n + b + \n = 15; the file is in cwd, so
	// the absolute path shows as its name
	require.Equal(t, message{text: "'a.txt' written, 2L 15B"}, a.msg)

	// the message lives until the next key
	typeKeys(a, "l")
	require.Equal(t, message{}, a.msg)
}

// :w <path> writes there and makes it the file's path, like Helix.
func TestWriteAs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.go")
	a := &App{buf: text.New([]byte("x"))}
	typeKeys(a, ":w "+path)
	enter(a)

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "x", string(got))
	require.Equal(t, path, a.path)
}

// A scratch buffer has nowhere to go: :w is an error, :wq doesn't quit
// and lose the text.
func TestWriteScratch(t *testing.T) {
	for _, cmd := range []string{"w", "wq"} {
		a := &App{buf: text.New([]byte("x"))}
		typeKeys(a, ":"+cmd)
		require.False(t, enter(a), ":%s", cmd)
		require.True(t, a.msg.err, ":%s", cmd)
	}
}

// :wq and :x write, then quit; a failed write keeps the editor open.
func TestWriteQuit(t *testing.T) {
	for _, cmd := range []string{"wq", "x"} {
		path := filepath.Join(t.TempDir(), "a.txt")
		a := &App{buf: text.New([]byte("x")), path: path}
		typeKeys(a, ":"+cmd)
		require.True(t, enter(a), ":%s", cmd)
		_, err := os.Stat(path)
		require.NoError(t, err, ":%s wrote", cmd)
	}

	// a directory that doesn't exist: WriteFile fails, no quit
	a := &App{buf: text.New([]byte("x")), path: filepath.Join(t.TempDir(), "no", "a.txt")}
	typeKeys(a, ":wq")
	require.False(t, enter(a))
	require.True(t, a.msg.err)
}

// An unknown command is an error message, not a crash or a quit; an
// empty line does nothing.
func TestUnknownCommand(t *testing.T) {
	a := &App{buf: text.New(nil)}
	typeKeys(a, ":foo bar")
	require.False(t, enter(a))
	require.Equal(t, message{text: "unknown command: foo", err: true}, a.msg)

	typeKeys(a, ":")
	require.False(t, enter(a))
	require.Equal(t, message{}, a.msg)
	require.Equal(t, mode.Normal, a.mode)
}

// Helix's rule: under cwd the path is relative, else under home it gets
// "~"; a relative path is shown as typed, a foreign one whole.
func TestDisplayPath(t *testing.T) {
	const cwd, home = "/home/u/code/kobza", "/home/u"
	cases := []struct {
		name, path, want string
	}{
		{"inside cwd", "/home/u/code/kobza/main.go", "main.go"},
		{"deep inside cwd", "/home/u/code/kobza/internal/text/buffer.go", "internal/text/buffer.go"},
		{"under home, outside cwd", "/home/u/notes.md", "~/notes.md"},
		{"elsewhere", "/etc/hosts", "/etc/hosts"},
		{"relative as typed", "../x/a.go", "../x/a.go"},
		// a sibling sharing the prefix is not inside: /home/u/code/kobza2
		{"prefix is not a parent", "/home/u/code/kobza2/a.go", "~/code/kobza2/a.go"},
		{"dotdot name is inside", "/home/u/code/kobza/..x", "..x"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, displayPath(c.path, cwd, home))
		})
	}
	require.Equal(t, "/a/b", displayPath("/a/b", "", ""), "no cwd, no home")
}

// Below 1 KiB plain bytes; from 1024 up one decimal in the biggest unit.
func TestHumanSize(t *testing.T) {
	cases := []struct {
		n    int
		want string
	}{
		{0, "0B"},
		{1023, "1023B"},
		{1024, "1.0KiB"},
		{1536, "1.5KiB"},
		{340 * 1024, "340.0KiB"},
		{5 << 20, "5.0MiB"},
		{3 << 30, "3.0GiB"},
		// GiB is the last unit: no TiB, the number just grows
		{2048 << 30, "2048.0GiB"},
	}
	for _, c := range cases {
		require.Equal(t, c.want, humanSize(c.n), "%d bytes", c.n)
	}
}

// Typing makes the buffer modified; :q then refuses and says why, :q!
// quits anyway, and :w makes it clean again so :q quits.
func TestQuitModified(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	a := &App{buf: text.New([]byte("x")), path: path}
	require.False(t, a.modified(), "fresh from disk")

	typeKeys(a, "iy")
	pressKey(a, tcell.KeyEscape)
	require.True(t, a.modified())

	typeKeys(a, ":q")
	require.False(t, enter(a), ":q with unsaved changes")
	require.True(t, a.msg.err)
	typeKeys(a, ":quit")
	require.False(t, enter(a), ":quit is :q")

	typeKeys(a, ":w")
	enter(a)
	require.False(t, a.modified(), "written")
	typeKeys(a, ":q")
	require.True(t, enter(a), ":q after :w")

	// a failed write leaves it modified
	a = &App{buf: text.New([]byte("x")), path: filepath.Join(t.TempDir(), "no", "a.txt")}
	typeKeys(a, "d:w")
	enter(a)
	require.True(t, a.modified(), "failed :w")
	typeKeys(a, ":q!")
	require.True(t, enter(a), ":q! drops the changes")
}

// :set line-number switches the gutter for the rest of the session, and
// says what it did not understand.
func TestSetLineNumber(t *testing.T) {
	a := &App{buf: text.New([]byte("abc"))}
	require.False(t, a.cfg.Editor.RelativeLineNumbers())

	run(a, "set line-number relative")
	require.True(t, a.cfg.Editor.RelativeLineNumbers())
	run(a, "set line-number absolute")
	require.False(t, a.cfg.Editor.RelativeLineNumbers())

	for _, line := range []string{"set", "set line-number", "set line-number sideways", "set nothing at-all"} {
		a.msg = message{}
		run(a, line)
		require.True(t, a.msg.err, line)
	}
	require.False(t, a.cfg.Editor.RelativeLineNumbers(), "none of those changed it")
}

// The setting reaches the screen: with it on, the lines above the cursor
// count down to it.
func TestRunDrawsRelativeNumbers(t *testing.T) {
	a := bufDir(t, map[string]string{"a.txt": "a\nb\nc\nd\ne\n"})
	a.cfg = config.Default()
	scr := tcell.NewSimulationScreen("UTF-8")
	require.NoError(t, scr.Init())
	scr.SetSize(40, 12)
	t.Cleanup(scr.Fini)
	a.scr = scr
	require.NoError(t, a.setTheme(config.DefaultTheme))
	run(a, "o a.txt")

	done := make(chan struct{})
	go func() {
		a.Run()
		close(done)
	}()
	for _, r := range "jj:set line-number relative" {
		scr.InjectKey(tcell.KeyRune, r, tcell.ModNone)
	}
	scr.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	for _, r := range ":qa" {
		scr.InjectKey(tcell.KeyRune, r, tcell.ModNone)
	}
	scr.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	<-done

	cells, w, _ := scr.GetContents()
	var got []string
	for y := range 5 {
		got = append(got, string(cells[y*w+1].Runes))
	}
	require.Equal(t, []string{"2", "1", "3", "1", "2"}, got)
}
