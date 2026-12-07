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
