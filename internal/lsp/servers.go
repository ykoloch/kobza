package lsp

import "os/exec"

// servers are the language servers to try for a language id, best first;
// the first whose program is installed is used.
var servers = map[string][][]string{
	"go":         {{"gopls"}},
	"c":          {{"clangd"}},
	"cpp":        {{"clangd"}},
	"rust":       {{"rust-analyzer"}},
	"python":     {{"basedpyright-langserver", "--stdio"}, {"pyright-langserver", "--stdio"}, {"pylsp"}, {"ruff", "server"}},
	"javascript": {{"typescript-language-server", "--stdio"}},
	"typescript": {{"typescript-language-server", "--stdio"}},
	"bash":       {{"bash-language-server", "start"}},
	"lua":        {{"lua-language-server"}},
	"nasm":       {{"asm-lsp"}},
	"toml":       {{"taplo", "lsp", "stdio"}},
	"yaml":       {{"yaml-language-server", "--stdio"}},
	"css":        {{"vscode-css-language-server", "--stdio"}},
	"html":       {{"vscode-html-language-server", "--stdio"}},
}

// Command is the command line of the server for language lang, if one is
// installed.
func Command(lang string) ([]string, bool) {
	for _, argv := range servers[lang] {
		if _, err := exec.LookPath(argv[0]); err == nil {
			return argv, true
		}
	}
	return nil, false
}

// LanguageID is what the protocol calls lang, where it differs from ours.
func LanguageID(lang string) string {
	if lang == "bash" {
		return "shellscript"
	}
	return lang
}

// Settings are what a server is told about how to work: its options at
// start, and its sections of the editor's configuration.
type Settings struct {
	Init     any
	Sections map[string]any
}

// SettingsFor is the settings of the server of lang: inlay hints, where a
// server has them off until asked, are on when inlay is.
func SettingsFor(lang string, inlay bool) Settings {
	switch {
	case lang == "go" && inlay:
		gopls := map[string]any{"hints": map[string]any{
			"assignVariableTypes":    true,
			"compositeLiteralFields": true,
			"compositeLiteralTypes":  true,
			"constantValues":         true,
			"functionTypeParameters": true,
			"parameterNames":         true,
			"rangeVariableTypes":     true,
		}}
		return Settings{Init: gopls, Sections: map[string]any{"gopls": gopls}}
	}
	return Settings{}
}
