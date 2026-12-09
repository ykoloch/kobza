// Package config reads Kobza's settings from config.toml, in Helix's
// format: the same keys mean the same things, and a Helix config's
// [editor] section can be dropped in as it is.
package config

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// DefaultTheme is the theme when the config names none.
const DefaultTheme = "catppuccin_mocha"

// Config is the whole file. Keys Kobza doesn't know are ignored, so a
// config written for Helix loads.
type Config struct {
	Theme  string `toml:"theme"`
	Editor Editor `toml:"editor"`
	// [[language]] tables, as in Helix's languages.toml: per-language
	// settings over the editor's
	Languages []Language `toml:"language"`
}

// Language is one [[language]] table: the settings of a language by the
// name Kobza knows it as ("go", "python").
type Language struct {
	Name       string `toml:"name"`
	AutoFormat *bool  `toml:"auto-format"`
	Formatter  struct {
		Command string   `toml:"command"`
		Args    []string `toml:"args"`
	} `toml:"formatter"`
}

// Language is the [[language]] table for a language, if the config has one.
func (c Config) Language(name string) (Language, bool) {
	for _, l := range c.Languages {
		if l.Name == name {
			return l, true
		}
	}
	return Language{}, false
}

// AutoFormat says whether files of a language are formatted when written:
// the language's own setting, else the editor's.
func (c Config) AutoFormat(name string) bool {
	if l, ok := c.Language(name); ok && l.AutoFormat != nil {
		return *l.AutoFormat
	}
	return c.Editor.AutoFormat
}

// AutoPairs says whether brackets and quotes are typed in pairs: on unless
// the config says false.
func (c Config) AutoPairs() bool {
	b, isBool := c.Editor.AutoPairsRaw.(bool)
	return !isBool || b
}

// Formatter is the command line the config sets for a language, if any.
func (c Config) Formatter(name string) ([]string, bool) {
	if l, ok := c.Language(name); ok && l.Formatter.Command != "" {
		return append([]string{l.Formatter.Command}, l.Formatter.Args...), true
	}
	return nil, false
}

// Line number styles: Editor.LineNumber is one of these.
const (
	LineNumberAbsolute = "absolute"
	LineNumberRelative = "relative"
)

// RelativeLineNumbers says whether the gutter counts from the cursor.
func (e Editor) RelativeLineNumbers() bool { return e.LineNumber == LineNumberRelative }

// Editor is the [editor] table.
type Editor struct {
	// lines of context kept around the cursor; Helix's default is 5
	Scrolloff int `toml:"scrolloff"`
	// "absolute" (the default) numbers the lines from the top; "relative"
	// numbers them by their distance from the cursor's line, which keeps
	// its own number, so 5j and 5k can be read off the screen
	LineNumber string `toml:"line-number"`
	// curly underlines for diagnostics, solid ones when off
	Undercurl bool `toml:"undercurl"`
	// read for Helix compatibility; used once completion exists
	AutoCompletion       bool `toml:"auto-completion"`
	CompletionTriggerLen int  `toml:"completion-trigger-len"`
	// bracket and quote pairs typed together; Helix's bool or table, only
	// false turns it off here
	AutoPairsRaw any `toml:"auto-pairs"`
	// format when writing a file, through the language server or a
	// formatter; Helix's default is on
	AutoFormat bool `toml:"auto-format"`
	// bool, or { focus-lost = true, after-delay = { enable = true, timeout = 3000 } }
	AutoSaveRaw any      `toml:"auto-save"`
	LSP         LSP      `toml:"lsp"`
	FileTree    FileTree `toml:"file-tree"`
	SoftWrap    SoftWrap `toml:"soft-wrap"`
	// a file changed by another program is read again when the buffer has
	// no edits of its own, and said so when it has
	AutoReload bool `toml:"auto-reload"`
}

// SoftWrap is the [editor.soft-wrap] table, Helix's: long lines are drawn
// on several rows, the file is not changed.
type SoftWrap struct {
	Enable bool `toml:"enable"`
	// a word of at most this many columns that doesn't fit goes whole to
	// the next row; a longer one is cut at the edge
	MaxWrap int `toml:"max-wrap"`
	// the indent a wrapped row keeps, at most
	MaxIndentRetain int `toml:"max-indent-retain"`
	// drawn at the start of a wrapped row, after the indent
	WrapIndicator string `toml:"wrap-indicator"`
}

// FileTree is the [editor.file-tree] table.
type FileTree struct {
	// columns of the panel; 0 is the default, 30 but a third of the screen
	// at most
	Width int `toml:"width"`
}

// LSP is the [editor.lsp] table.
type LSP struct {
	DisplayInlayHints bool `toml:"display-inlay-hints"`
	// mark the other places the symbol under the cursor occurs; off unless
	// asked for, it makes a word look selected
	HighlightReferences bool `toml:"highlight-references"`
}

// AutoSave says when buffers are saved without asking.
type AutoSave struct {
	FocusLost bool
	// zero: not after a delay; else milliseconds of quiet after an edit
	DelayMs int
}

// AutoSave reads the auto-save setting in either of Helix's forms.
func (e Editor) AutoSave() AutoSave {
	switch v := e.AutoSaveRaw.(type) {
	case bool:
		return AutoSave{FocusLost: v}
	case map[string]any:
		var out AutoSave
		out.FocusLost, _ = v["focus-lost"].(bool)
		if d, ok := v["after-delay"].(map[string]any); ok {
			if on, _ := d["enable"].(bool); on {
				out.DelayMs = 3000 // Helix's default
				if ms, ok := d["timeout"].(int64); ok && ms > 0 {
					out.DelayMs = int(ms)
				}
			}
		}
		return out
	}
	return AutoSave{}
}

// Default is what a missing config means.
func Default() Config {
	return Config{
		Theme: DefaultTheme,
		Editor: Editor{
			Scrolloff: 5, AutoFormat: true, AutoReload: true, AutoCompletion: true, CompletionTriggerLen: 2, LSP: LSP{},
			SoftWrap: SoftWrap{MaxWrap: 20, MaxIndentRetain: 40, WrapIndicator: "↪ "},
		},
	}
}

// Path is where the config lives: $XDG_CONFIG_HOME/kobza/config.toml,
// else ~/.config/kobza/config.toml.
func Path() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "kobza", "config.toml")
}

// Load reads the config at path over the defaults. A missing file is not
// an error; a broken one gives the defaults and the error to show.
func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return Default(), err
	}
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return Default(), err
	}
	if cfg.Theme == "" {
		cfg.Theme = DefaultTheme
	}
	return cfg, nil
}
