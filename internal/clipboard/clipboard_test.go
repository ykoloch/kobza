package clipboard

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func installed(names ...string) func(string) (string, error) {
	return func(n string) (string, error) {
		for _, have := range names {
			if have == n {
				return "/usr/bin/" + n, nil
			}
		}
		return "", errors.New("not found")
	}
}

func noRun([]string, string) (string, error) { return "", nil }

// Wayland wins when both sessions' tools are around; X11 tools are used
// only under X11; with nothing suitable there is no provider.
func TestDetect(t *testing.T) {
	cases := []struct {
		name string
		goos string
		env  map[string]string
		have []string
		want string // the copy command, "" for none
	}{
		{"wayland", "linux", map[string]string{"WAYLAND_DISPLAY": "w0", "DISPLAY": ":0"}, []string{"wl-copy", "wl-paste", "xclip"}, "wl-copy"},
		{"x11 xclip", "linux", map[string]string{"DISPLAY": ":0"}, []string{"xclip", "xsel"}, "xclip"},
		{"x11 xsel", "linux", map[string]string{"DISPLAY": ":0"}, []string{"xsel"}, "xsel"},
		// wl-copy without wl-paste is half a tool: skipped
		{"half a wayland tool", "linux", map[string]string{"WAYLAND_DISPLAY": "w0"}, []string{"wl-copy"}, ""},
		{"tools but no session", "linux", nil, []string{"xclip", "wl-copy", "wl-paste"}, ""},
		// macOS: its own tools, in any session, and before XQuartz's xclip
		{"macos", "darwin", nil, []string{"pbcopy", "pbpaste"}, "pbcopy"},
		{"macos under xquartz", "darwin", map[string]string{"DISPLAY": ":0"}, []string{"xclip", "pbcopy", "pbpaste"}, "pbcopy"},
		{"macos with half of them", "darwin", nil, []string{"pbcopy"}, ""},
		{"macos has no use for x11 tools", "darwin", map[string]string{"DISPLAY": ":0"}, []string{"xclip"}, ""},
		// the macOS tools mean nothing on Linux
		{"linux ignores pbcopy", "linux", nil, []string{"pbcopy", "pbpaste"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := detect(c.goos, env(c.env), installed(c.have...), noRun)
			if c.want == "" {
				require.Nil(t, s)
				return
			}
			require.Equal(t, c.want, s.t.copy[0])
		})
	}
}

// Set feeds the text to the copy command on stdin; Get returns what the
// paste command printed.
func TestSetGet(t *testing.T) {
	var gotArgs []string
	var gotStdin string
	run := func(args []string, stdin string) (string, error) {
		gotArgs, gotStdin = args, stdin
		return "from clipboard", nil
	}
	s := detect("linux", env(map[string]string{"WAYLAND_DISPLAY": "w0"}), installed("wl-copy", "wl-paste"), run)

	require.NoError(t, s.Set("hello"))
	require.Equal(t, []string{"wl-copy"}, gotArgs)
	require.Equal(t, "hello", gotStdin)

	text, err := s.Get()
	require.NoError(t, err)
	require.Equal(t, "from clipboard", text)
	require.Equal(t, "wl-paste", gotArgs[0])
}

// pbcopy and pbpaste take the text's encoding from the locale: they are run
// with a UTF-8 one even when the terminal was started with none.
func TestMacToolsGetAUTF8Locale(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\nprintf %s \"$LC_CTYPE\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pbpaste"), []byte(script), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LC_CTYPE", "C")

	out, err := execRun([]string{"pbpaste"}, "")
	require.NoError(t, err)
	require.Equal(t, "UTF-8", out)
}
