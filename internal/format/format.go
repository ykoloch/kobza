// Package format runs external code formatters: a program that reads the
// source on stdin and writes the formatted source to stdout.
package format

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"time"
)

// Timeout ends a formatter that hangs.
const Timeout = 10 * time.Second

// builtin lists the formatters tried for a language when the config names
// none and no language server formats, best first; "{file}" is replaced by
// the path, for formatters that pick their style from the file's name.
var builtin = map[string][][]string{
	"go":         {{"gofmt"}},
	"rust":       {{"rustfmt", "--edition", "2021"}},
	"python":     {{"ruff", "format", "--stdin-filename", "{file}", "-"}, {"black", "-q", "-"}},
	"c":          {{"clang-format", "--assume-filename={file}"}},
	"cpp":        {{"clang-format", "--assume-filename={file}"}},
	"javascript": {{"prettier", "--stdin-filepath", "{file}"}},
	"typescript": {{"prettier", "--stdin-filepath", "{file}"}},
	"css":        {{"prettier", "--stdin-filepath", "{file}"}},
	"html":       {{"prettier", "--stdin-filepath", "{file}"}},
	"json":       {{"prettier", "--stdin-filepath", "{file}"}},
	"yaml":       {{"prettier", "--stdin-filepath", "{file}"}},
	"markdown":   {{"prettier", "--stdin-filepath", "{file}"}},
	"lua":        {{"stylua", "-"}},
	"toml":       {{"taplo", "fmt", "-"}},
	"bash":       {{"shfmt"}},
}

// Builtin is the command line of an installed formatter for the
// language; false if there is none.
func Builtin(lang string) ([]string, bool) {
	for _, argv := range builtin[lang] {
		if _, err := exec.LookPath(argv[0]); err == nil {
			return argv, true
		}
	}
	return nil, false
}

// Run feeds src to the formatter and returns what it prints. An error
// carries the first line the formatter complained with.
func Run(argv []string, path string, src []byte) ([]byte, error) {
	args := make([]string, len(argv)-1)
	for i, a := range argv[1:] {
		args[i] = strings.ReplaceAll(a, "{file}", path)
	}
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], args...)
	cmd.Stdin = bytes.NewReader(src)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		first, _, _ := strings.Cut(strings.TrimSpace(errOut.String()), "\n")
		if ctx.Err() != nil {
			first = "timed out"
		}
		if first == "" {
			first = err.Error()
		}
		return nil, &Error{Msg: first}
	}
	return out.Bytes(), nil
}

// Error is a formatter that failed, and what it said.
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }
