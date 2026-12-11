# Kobza

A small, terminal-first modal text editor written in Go. It looks and feels
like [Helix](https://helix-editor.com): modal, pickers for everything,
tree-sitter highlighting and a built-in language server client. Its editing
grammar is **select first, then act**, the order people already know from
graphical editors.

> **Status: early alpha.** It is my daily editor for Go, C and small
> projects, and it is rough in places. Expect missing features and changed
> keys. Linux is the platform it is developed on; macOS builds exist but are
> new. Bug reports are welcome.

*(Kobza is a Ukrainian stringed folk instrument.)*

![Kobza editing a Go file: select first, then act](docs/demo/demo.gif)

What the recording does, step by step. Click the picture to see it full size.

| Keys | What happens |
|------|--------------|
| `3w` `d` `u` | select three words, delete them, bring them back |
| `mi"` `c` | select what is inside the quotes, change it |
| `miw` `A-o` `A-o` `A-o` | the word, then the syntax node around it, three times, up to the body of the function |
| `s` `names` `c` | select every match of a regex inside the selection, change all of them at once |
| `]f` `z a` | select the next function, fold it |
| `]g` | go to the next change since the last commit |
| `Space /` `Space f` | search the whole project, open a file by a few letters |

## Why another modal editor

- **Object, then verb.** A motion selects a range, a command acts on it:
  `w` selects a word, `d` deletes it. `3w` selects all three words as one
  span, so you see what is about to change before you change it. The grammar
  is deliberately not Vim's verb-then-motion, and Kobza is not
  Vim-compatible.
- **Helix-grade UX.** Fuzzy pickers with preview, a space menu that shows
  what each key does, multiple selections, a command palette, 200+ bundled
  themes in Helix format.
- **One binary, nothing to install around it.** Tree-sitter grammars and
  themes are built in. Language servers are picked up from your `PATH`.
- **Goal:** inline AI completion (ghost text, like GoLand's) as an optional
  layer on top. It is **not built yet**; today Kobza is the editor underneath.

## Install

### Download

Binaries for Linux and macOS (amd64 and arm64 each) are attached to each
[release](../../releases). Unpack the archive and put `kobza` on your `PATH`.
Each release has a `SHA256SUMS` file. A binary downloaded in a browser is
quarantined by macOS: run `xattr -d com.apple.quarantine kobza` once.

### Build from source

You need Go 1.27 or newer and a C compiler (tree-sitter is built with cgo;
on macOS that is the Xcode command line tools, `xcode-select --install`).

```sh
git clone https://github.com/ykoloch/kobza
cd kobza
go build -o kobza .
```

For the system clipboard install `wl-clipboard` (Wayland) or `xclip` / `xsel`
(X11); macOS has `pbcopy` and `pbpaste` already. Without a clipboard tool Kobza
still works with its own registers.

### Platforms

| Platform | State |
|----------|-------|
| Linux    | developed and tested here |
| macOS    | experimental: built and tested in CI, system clipboard through `pbcopy`; not used daily by the author yet |
| Windows  | not supported |

### macOS terminal setup

- **Alt keys.** Bindings like `A-d` need Option to act as Alt. In Terminal.app:
  Settings → Profiles → Keyboard → "Use Option as Meta key". In iTerm2:
  Profiles → Keys → Left Option key: Esc+. In kitty, WezTerm and Ghostty:
  `macos_option_as_alt yes` / `macos-option-as-alt = true`.
- **Colors.** Terminal.app has 256 colors, not true color: themes are
  approximated there. iTerm2, kitty, WezTerm and Ghostty show them as designed.
- **Icons.** The file tree and statusline use Nerd Font glyphs: set a
  [Nerd Font](https://www.nerdfonts.com) in the terminal profile.

## Start

```sh
kobza file.go     # open a file, the file tree on the left
kobza project/    # open a folder: pick a file in the tree
kobza --tutor     # the interactive tutorial, start here
kobza --version
```

Inside the editor, `:tutor` restarts the tutorial. It teaches the
whole grammar and never touches your files.

A few keys to get going:

| Keys | What |
|------|------|
| `w` `b` `e` | select the next word, the previous word, to the end of the word |
| `x` | select the line |
| `d` `c` | delete, change the selection |
| `i` `a` `Esc` | insert, append, back to normal mode |
| `mi(` `ma(` | select inside, around a pair of brackets |
| `Space f` | open a file by name |
| `Space e` | the file tree |
| `Space ?` | the command palette: every command with its keys |
| `Space k` `Space r` `Space a` | hover, rename, code actions (language server) |
| `C-w v` `C-w s` | split the window |
| `z a` | fold or unfold at the cursor |
| `:w` `:q` | write, quit |

`Space` and `C-w` show a menu of what comes next.

## Language support

Syntax highlighting (tree-sitter) works out of the box for Go, C, C++,
Python, JavaScript, TypeScript, HTML, CSS, Bash, Rust, Lua, TOML, YAML and
NASM.

The language client starts the first of these that is on your `PATH`:

| Language | Server |
|----------|--------|
| Go | `gopls` |
| C, C++ | `clangd` |
| Rust | `rust-analyzer` |
| Python | `basedpyright-langserver`, `pyright-langserver`, `pylsp`, `ruff server` |
| JavaScript, TypeScript | `typescript-language-server` |
| Bash | `bash-language-server` |
| Lua | `lua-language-server` |
| NASM | `asm-lsp` |
| TOML | `taplo` |
| YAML | `yaml-language-server` |
| CSS, HTML | `vscode-css-language-server`, `vscode-html-language-server` |

![Kobza editing a C file with the ao theme](docs/demo/demo-c.gif)

The same keys on a C file, with `clangd` and the bundled `ao` theme.

With a server running you get diagnostics, go to definition, references,
hover, completion with snippets, inlay hints, rename, code actions, symbol
pickers and format on write.

## Configuration

`~/.config/kobza/config.toml` (or `$XDG_CONFIG_HOME/kobza/config.toml`). The
format and the key names follow Helix, so a Helix config mostly loads as it
is; keys Kobza does not know are ignored.

```toml
theme = "catppuccin_mocha"

[editor]
scrolloff = 5
line-number = "relative"        # or "absolute"
undercurl = true
auto-format = true
auto-reload = true              # re-read files changed by other programs
auto-save = { focus-lost = true, after-delay = { enable = true, timeout = 3000 } }

[editor.lsp]
display-inlay-hints = true
highlight-references = false

[editor.soft-wrap]
enable = false                  # long lines on several rows; `:toggle-soft-wrap`
max-wrap = 20                   # a word up to this wide moves whole to the next row
max-indent-retain = 40          # the indent a wrapped row keeps, at most
wrap-indicator = "↪ "

[[language]]
name = "go"
formatter = { command = "gofumpt" }
```

A file changed by another program is read again at once if the buffer has no
edits of its own (`u` brings the old text back). If it has, you are told, and
`:w` refuses to overwrite the other change: `:reload` takes it, `:w!` writes yours.

`:config` opens the file, `:cfgr` applies it without a restart, `:theme`
picks a theme with a live preview, and `:set line-number relative` changes an
option until you quit.

## Roadmap

1. Terminal editor with a piece-table buffer: done.
2. Tree-sitter highlighting and text objects: done.
3. Language server client: done, still growing.
4. **AI completion layer**, a swappable provider (cloud or local) with inline
   ghost text. Completion only, no chat or agents: next.
5. Plugins, last, if ever.

Not done: Windows, resizing windows, a debugger.

## Contributing

Issues and ideas are welcome. Build and test with:

```sh
go build ./... && go test ./...
```

The code is split into small packages under `internal/`; `app.go` only wires
them together. The tests run without a terminal, on tcell's simulation screen.

## License

[MIT](LICENSE)
