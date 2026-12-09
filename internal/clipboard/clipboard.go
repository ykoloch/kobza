// Package clipboard talks to the system clipboard through the tools the
// desktop already has: pbcopy and pbpaste on macOS, wl-clipboard on Wayland,
// xclip or xsel on X11.
package clipboard

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// tool is a copy and a paste command that go together.
type tool struct {
	copy, paste []string
}

// System runs a tool; build one with Detect.
type System struct {
	t tool
	// run executes a command with stdin and returns its stdout; swapped
	// out in tests.
	run func(args []string, stdin string) (string, error)
}

// Detect picks the first tool installed that suits the session, or
// returns nil when there is none.
func Detect() *System {
	return detect(runtime.GOOS, os.Getenv, exec.LookPath, execRun)
}

func detect(goos string, getenv func(string) string, lookPath func(string) (string, error), run func([]string, string) (string, error)) *System {
	has := func(name string) bool {
		_, err := lookPath(name)
		return err == nil
	}
	var cands []tool
	// macOS has its own, in every session, X11 under XQuartz or not
	if goos == "darwin" && has("pbcopy") && has("pbpaste") {
		cands = append(cands, tool{[]string{"pbcopy"}, []string{"pbpaste"}})
	}
	if goos != "darwin" && getenv("WAYLAND_DISPLAY") != "" && has("wl-copy") && has("wl-paste") {
		cands = append(cands, tool{[]string{"wl-copy"}, []string{"wl-paste", "--no-newline"}})
	}
	if goos != "darwin" && getenv("DISPLAY") != "" {
		if has("xclip") {
			cands = append(cands, tool{
				[]string{"xclip", "-selection", "clipboard", "-in"},
				[]string{"xclip", "-selection", "clipboard", "-out"},
			})
		}
		if has("xsel") {
			cands = append(cands, tool{
				[]string{"xsel", "--clipboard", "--input"},
				[]string{"xsel", "--clipboard", "--output"},
			})
		}
	}
	if len(cands) == 0 {
		return nil
	}
	return &System{t: cands[0], run: run}
}

// Set puts text on the clipboard.
func (s *System) Set(text string) error {
	_, err := s.run(s.t.copy, text)
	return err
}

// Get reads the clipboard's text.
func (s *System) Get() (string, error) {
	return s.run(s.t.paste, "")
}

func execRun(args []string, stdin string) (string, error) {
	cmd := exec.Command(args[0], args[1:]...)
	// pbcopy and pbpaste read the locale to know the text's encoding, and a
	// terminal started without LANG would have them mangle anything but ASCII
	if args[0] == "pbcopy" || args[0] == "pbpaste" {
		cmd.Env = append(os.Environ(), "LC_CTYPE=UTF-8")
	}
	cmd.Stdin = strings.NewReader(stdin)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(errOut.String()); msg != "" {
			return "", errors.New(args[0] + ": " + msg)
		}
		return "", err
	}
	return out.String(), nil
}
