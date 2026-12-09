package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func write(t *testing.T, content string) string {
	p := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
	return p
}

// No file: the defaults, with Catppuccin Mocha.
func TestMissing(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "none.toml"))
	require.NoError(t, err)
	require.Equal(t, "catppuccin_mocha", cfg.Theme)
	require.Equal(t, 5, cfg.Editor.Scrolloff)
	_, err = Load("")
	require.NoError(t, err)
}

// A Helix config loads as it is: known keys are read, others ignored,
// and what it leaves out keeps the default.
func TestHelixConfig(t *testing.T) {
	cfg, err := Load(write(t, `
theme = "ao"

[editor]
undercurl = true
scrolloff = 3
completion-trigger-len = 1
auto-save = { focus-lost = true, after-delay = { enable = true, timeout = 1500 } }
line-number = "relative"

[editor.lsp]
display-inlay-hints = true

[keys.normal]
x = "delete_selection"
`))
	require.NoError(t, err)
	require.Equal(t, "ao", cfg.Theme)
	require.True(t, cfg.Editor.Undercurl)
	require.Equal(t, 3, cfg.Editor.Scrolloff)
	require.Equal(t, 1, cfg.Editor.CompletionTriggerLen)
	require.True(t, cfg.Editor.AutoCompletion, "kept its default")
	require.True(t, cfg.Editor.LSP.DisplayInlayHints)
	require.Equal(t, AutoSave{FocusLost: true, DelayMs: 1500}, cfg.Editor.AutoSave())
	require.True(t, cfg.Editor.RelativeLineNumbers())
}

// Numbers count from the top unless the config says otherwise.
func TestLineNumberDefault(t *testing.T) {
	require.False(t, Default().Editor.RelativeLineNumbers())
	cfg, err := Load(write(t, "[editor]\nline-number = \"absolute\"\n"))
	require.NoError(t, err)
	require.False(t, cfg.Editor.RelativeLineNumbers())
}

// The other places of the symbol under the cursor are not marked unless the
// config asks for it.
func TestHighlightReferencesOffByDefault(t *testing.T) {
	require.False(t, Default().Editor.LSP.HighlightReferences)
	cfg, err := Load(write(t, "[editor.lsp]\nhighlight-references = true\n"))
	require.NoError(t, err)
	require.True(t, cfg.Editor.LSP.HighlightReferences)
}

// The file tree's width comes from [editor.file-tree]; 0, the default, is
// left to the layout.
func TestFileTreeWidth(t *testing.T) {
	require.Zero(t, Default().Editor.FileTree.Width)
	cfg, err := Load(write(t, "[editor.file-tree]\nwidth = 40\n"))
	require.NoError(t, err)
	require.Equal(t, 40, cfg.Editor.FileTree.Width)
}

func TestAutoSaveForms(t *testing.T) {
	load := func(s string) AutoSave {
		cfg, err := Load(write(t, s))
		require.NoError(t, err)
		return cfg.Editor.AutoSave()
	}
	require.Equal(t, AutoSave{}, load(""))
	require.Equal(t, AutoSave{FocusLost: true}, load("[editor]\nauto-save = true"))
	require.Equal(t, AutoSave{DelayMs: 3000}, load("[editor]\nauto-save = { after-delay = { enable = true } }"))
	require.Equal(t, AutoSave{}, load("[editor]\nauto-save = { after-delay = { enable = false, timeout = 10 } }"))
}

// A broken file gives the defaults and says why.
func TestBroken(t *testing.T) {
	cfg, err := Load(write(t, "theme = "))
	require.Error(t, err)
	require.Equal(t, Default(), cfg)
}

// Formatting on write is on by default, can be turned off for all or for
// one language, and a language can name its own formatter.
func TestAutoFormat(t *testing.T) {
	cfg, _ := Load("")
	require.True(t, cfg.AutoFormat("go"))

	cfg, err := Load(write(t, `
[editor]
auto-format = false

[[language]]
name = "go"
auto-format = true
formatter = { command = "gofumpt", args = ["-extra"] }

[[language]]
name = "python"
`))
	require.NoError(t, err)
	require.True(t, cfg.AutoFormat("go"), "the language wins")
	require.False(t, cfg.AutoFormat("python"), "no setting there: the editor's")
	require.False(t, cfg.AutoFormat("c"))
	argv, ok := cfg.Formatter("go")
	require.True(t, ok)
	require.Equal(t, []string{"gofumpt", "-extra"}, argv)
	_, ok = cfg.Formatter("python")
	require.False(t, ok)
}

// [editor.soft-wrap] is Helix's table: off unless asked for, and the keys
// left out keep Helix's defaults.
func TestSoftWrap(t *testing.T) {
	cfg, err := Load(write(t, "[editor.soft-wrap]\nenable = true\nwrap-indicator = \">\"\n"))
	require.NoError(t, err)
	require.Equal(t, SoftWrap{Enable: true, MaxWrap: 20, MaxIndentRetain: 40, WrapIndicator: ">"}, cfg.Editor.SoftWrap)

	cfg, err = Load(write(t, ""))
	require.NoError(t, err)
	require.Equal(t, SoftWrap{MaxWrap: 20, MaxIndentRetain: 40, WrapIndicator: "↪ "}, cfg.Editor.SoftWrap)
}
