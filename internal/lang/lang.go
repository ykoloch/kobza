// Package lang tells a file's language from its name: for the statusline
// now, for picking a tree-sitter grammar later.
package lang

import (
	"path/filepath"
	"strings"
)

// Lang is a language's id, like Helix's ("go", "c"), and its Nerd Font icon.
type Lang struct {
	Name string
	Icon rune
}

// byName wins over byExt: files known by their whole name.
var byName = map[string]Lang{
	"go.mod":   {"go", ''},
	"go.sum":   {"go", ''},
	"Makefile": {"make", ''},
}

var byExt = map[string]Lang{
	".go":   {"go", ''},
	".zig":  {"zig", ''},
	".c":    {"c", ''},
	".h":    {"c", ''},
	".cpp":  {"cpp", ''},
	".rs":   {"rust", ''},
	".py":   {"python", ''},
	".js":   {"javascript", ''},
	".ts":   {"typescript", ''},
	".lua":  {"lua", ''},
	".sh":   {"bash", ''},
	".md":   {"markdown", ''},
	".toml": {"toml", ''},
	".json": {"json", ''},
	".asm":  {"nasm", '\ue637'},
	".nasm": {"nasm", '\ue637'},
	".html": {"html", ''},
	".css":  {"css", ''},
}

// Detect returns the language of the file at path, or the zero Lang when
// it's unknown or there is no file.
func Detect(path string) Lang {
	base := filepath.Base(path)
	if l, ok := byName[base]; ok {
		return l
	}
	return byExt[strings.ToLower(filepath.Ext(base))]
}

// indents is how Helix indents each language: the unit and its width.
var indents = map[string]struct {
	unit  string
	width int
}{
	"go": {"\t", 4}, "make": {"\t", 4},
	"rust": {"    ", 4}, "python": {"    ", 4},
	"c": {"  ", 2}, "cpp": {"  ", 2}, "javascript": {"  ", 2}, "typescript": {"  ", 2},
	"html": {"  ", 2}, "css": {"  ", 2}, "bash": {"  ", 2}, "lua": {"  ", 2},
	"toml": {"  ", 2}, "yaml": {"  ", 2}, "json": {"  ", 2}, "markdown": {"  ", 2},
	"nasm": {"        ", 8},
}

// Indent is the unit of one indentation level for the language and its
// width in columns, as Helix has them; a tab for any other.
func Indent(name string) (unit string, width int) {
	if i, ok := indents[name]; ok {
		return i.unit, i.width
	}
	return "\t", 4
}
