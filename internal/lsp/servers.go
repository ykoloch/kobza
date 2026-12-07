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
