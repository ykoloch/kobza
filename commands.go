package main

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/ykoloch/kobza/internal/edit"
	"github.com/ykoloch/kobza/internal/lsp"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/motion"
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/register"
	"github.com/ykoloch/kobza/internal/selection"
	"github.com/ykoloch/kobza/internal/text"
)

// command is a named thing the editor can do: the key table and the
// command palette both read this list, so a command can't be bound to a
// key and missing from the palette, or the other way round.
type command struct {
	name string // Helix's name: yank, paste_after, ...
	doc  string
	// keys is how it is typed in normal mode: "h", "A-d" for Alt-d, "g l"
	// for a prefix and a key, "space f". Empty: palette only.
	keys string
	// run takes the count typed before the key, at least 1.
	run func(a *App, n int)
	// typed is a ':' command line the palette runs as it is; the
	// command's name is shown with a colon.
	typed string
	// prefix marks a key that only waits for the next one: not in the palette
	prefix bool
}

// prefixes are the first keys of two-key bindings, by the name keys uses.
var prefixes = map[rune]string{'g': "g", ' ': "space", 'm': "m", ']': "]", '[': "[", 'z': "z", pendingWindow: "C-w"}

// keyName is a key as the keys field spells it: "h", "A-d", "space".
func keyName(key rune, alt bool) string {
	name := string(key)
	if key == ' ' {
		name = "space"
	}
	if alt {
		return "A-" + name
	}
	return name
}

// bindings is the key table, built from commands in init.
var bindings = map[string]*command{}

// move wraps a motion into a command: it moves, or in Select mode extends.
func step(m motion.Motion) func(*App, int) {
	return func(a *App, n int) { a.sel = a.step(m, n) }
}

func span(m motion.Motion) func(*App, int) {
	return func(a *App, n int) { a.sel = a.span(m, n) }
}

func jump(m motion.Motion) func(*App, int) {
	return func(a *App, _ int) { a.sel = a.jump(m) }
}

// commands is every command, in the order the palette shows them.
var commands []command

func init() {
	commands = []command{
		// motions: word objects span the whole way, 3w is three words
		{name: "move_char_left", doc: "Move left", keys: "h", run: step(motion.Left)},
		{name: "move_char_right", doc: "Move right", keys: "l", run: step(motion.Right)},
		{name: "move_line_down", doc: "Move down", keys: "j", run: func(a *App, n int) { a.sel = a.step(a.vertical(1), n) }},
		{name: "move_line_up", doc: "Move up", keys: "k", run: func(a *App, n int) { a.sel = a.step(a.vertical(-1), n) }},
		{name: "move_next_word_start", doc: "Select to the next word start", keys: "w", run: span(motion.NextWordStart)},
		{name: "move_prev_word_start", doc: "Select to the previous word start", keys: "b", run: span(motion.PrevWordStart)},
		{name: "move_next_word_end", doc: "Select to the next word end", keys: "e", run: span(motion.NextWordEnd)},
		{name: "collapse_selection", doc: "Collapse the selection to the cursor", keys: ";", run: func(a *App, _ int) {
			a.sel = a.sel.Transform(func(r text.Range) text.Range { return motion.Deselect(a.buf, r) })
		}},
		{name: "half_page_down", doc: "Scroll half a page down", keys: "C-d", run: func(a *App, _ int) { a.halfPage(true) }},
		{name: "half_page_up", doc: "Scroll half a page up", keys: "C-u", run: func(a *App, _ int) { a.halfPage(false) }},

		{name: "goto_prefix", keys: "g", prefix: true, run: func(a *App, n int) { a.pending, a.objCount = 'g', n }},
		{name: "goto_line_end", doc: "Select to the line end", keys: "g l", run: jump(motion.LineEnd)},
		{name: "goto_line_start", doc: "Select to the line start", keys: "g h", run: jump(motion.LineStart)},
		{name: "goto_first_nonwhitespace", doc: "Select to the first non-blank of the line", keys: "g s", run: jump(motion.FirstNonBlank)},
		// 42gg is line 42, like 42G; no count is the start of the file
		{name: "goto_file_start", doc: "Go to the start of the file, or to line N", keys: "g g", run: func(a *App, n int) {
			a.pushJump()
			if a.counted {
				a.sel = a.jumpTo0(motion.GotoLine(a.buf, n-1))
				return
			}
			jump(motion.FileStart)(a, n)
		}},
		{name: "goto_last_line", doc: "Go to the last line", keys: "g e", run: func(a *App, n int) {
			a.pushJump()
			jump(motion.LastLine)(a, n)
		}},

		{name: "select_mode", doc: "Enter or leave Select mode", keys: "v", run: func(a *App, _ int) { a.toggleSelect() }},

		// editing
		{name: "delete_selection", doc: "Delete the selection, copying it", keys: "d", run: func(a *App, _ int) {
			a.yank(register.Default, false, false)
			a.checkpoint()
			a.editRanges(edit.Delete)
			a.leaveSelect()
		}},
		{name: "delete_selection_noyank", doc: "Delete the selection without copying", keys: "A-d", run: func(a *App, _ int) {
			a.checkpoint()
			a.editRanges(edit.Delete)
			a.leaveSelect()
		}},
		// c is the cut and the typing after it, one undo step
		{name: "change_selection", doc: "Change the selection, copying it", keys: "c", run: func(a *App, _ int) {
			a.yank(register.Default, false, false)
			a.change()
		}},
		{name: "change_selection_noyank", doc: "Change the selection without copying it", keys: "A-c", run: func(a *App, _ int) { a.change() }},
		{name: "replace", doc: "Replace every selected character with the next key", keys: "r", run: func(a *App, _ int) { a.pending = 'r' }},
		{name: "insert_mode", doc: "Insert before the selection", keys: "i", run: func(a *App, _ int) {
			a.mode = mode.Insert
			a.sel = a.sel.Transform(func(r text.Range) text.Range {
				return text.Range{Anchor: r.From(), Head: r.From()}
			})
		}},
		// an empty cursor steps past its rune, but not past '\n' onto the next line
		{name: "append_mode", doc: "Insert after the selection", keys: "a", run: func(a *App, _ int) {
			a.mode = mode.Insert
			a.sel = a.sel.Transform(func(r text.Range) text.Range {
				end := r.MinWidth1(a.buf).To()
				if c, _ := a.buf.RuneAt(r.Head); r.Anchor == r.Head && c == '\n' {
					end = r.Head
				}
				return text.Range{Anchor: end, Head: end}
			})
		}},
		{name: "insert_at_line_end", doc: "Insert at the end of the line", keys: "A", run: func(a *App, _ int) {
			a.mode = mode.Insert
			a.sel = a.sel.Transform(func(r text.Range) text.Range {
				end := motion.LineEnd(a.buf, r).To()
				return text.Range{Anchor: end, Head: end}
			})
		}},
		{name: "insert_at_line_start", doc: "Insert at the first non-blank of the line", keys: "I", run: func(a *App, _ int) {
			a.mode = mode.Insert
			a.sel = a.sel.Transform(func(r text.Range) text.Range {
				target := motion.FirstNonBlank(a.buf, r).From()
				return text.Range{Anchor: target, Head: target}
			})
		}},
		{name: "open_below", doc: "Open a new line below", keys: "o", run: func(a *App, _ int) {
			a.mode = mode.Insert
			a.checkpointInsert()
			st := a.indentStyle()
			a.editRanges(func(buf *text.Buffer, r text.Range) text.Range { return edit.OpenBelowIn(buf, r, st) })
		}},
		{name: "open_above", doc: "Open a new line above", keys: "O", run: func(a *App, _ int) {
			a.mode = mode.Insert
			a.checkpointInsert()
			a.editRanges(edit.OpenAbove)
		}},
		{name: "undo", doc: "Undo", keys: "u", run: func(a *App, _ int) { a.undo() }},
		{name: "redo", doc: "Redo", keys: "U", run: func(a *App, _ int) { a.redo() }},
		{name: "yank", doc: "Yank the selections", keys: "y", run: func(a *App, _ int) {
			a.yank(register.Default, false, true)
			a.leaveSelect()
		}},
		{name: "paste_after", doc: "Paste after the selections", keys: "p", run: func(a *App, n int) { a.paste(register.Default, true, n) }},
		{name: "paste_before", doc: "Paste before the selections", keys: "P", run: func(a *App, n int) { a.paste(register.Default, false, n) }},
		{name: "replace_with_yanked", doc: "Replace the selections with the yanked text", keys: "R", run: func(a *App, n int) {
			a.replaceWithRegister(register.Default, n)
		}},

		// selections
		{name: "copy_selection_on_next_line", doc: "Copy the selections to the next line", keys: "C", run: func(a *App, n int) {
			a.sel = selection.CopyOnLine(a.buf, a.sel, true, n)
		}},
		{name: "copy_selection_on_prev_line", doc: "Copy the selections to the previous line", keys: "A-C", run: func(a *App, n int) {
			a.sel = selection.CopyOnLine(a.buf, a.sel, false, n)
		}},
		{name: "keep_primary_selection", doc: "Keep only the primary selection", keys: ",", run: func(a *App, _ int) { a.sel = a.sel.KeepPrimary() }},
		{name: "remove_primary_selection", doc: "Remove the primary selection", keys: "A-,", run: func(a *App, _ int) {
			if sel, ok := a.sel.RemovePrimary(); ok {
				a.sel = sel
			} else {
				a.msg = message{text: "no selections remaining", err: true}
			}
		}},
		{name: "rotate_selections_backward", doc: "Make the previous selection primary", keys: "(", run: func(a *App, n int) { a.sel = a.sel.RotatePrimary(-n) }},
		{name: "rotate_selections_forward", doc: "Make the next selection primary", keys: ")", run: func(a *App, n int) { a.sel = a.sel.RotatePrimary(n) }},
		{name: "extend_line_below", doc: "Select the line, or add the next one", keys: "x", run: func(a *App, n int) {
			a.sel = a.sel.Transform(func(r text.Range) text.Range { return motion.Lines(a.buf, r, n) })
		}},
		{name: "select_all", doc: "Select the whole file", keys: "%", run: func(a *App, _ int) { a.sel = selection.SelectAll(a.buf) }},
		{name: "select_regex", doc: "Select the matches of a regex inside the selections", keys: "s", run: func(a *App, _ int) {
			a.openRegexPrompt("select:", func(re *regexp.Regexp) {
				sel, ok := selection.SelectMatches(a.buf, a.sel, re)
				a.applyOrNothing(sel, ok)
			})
		}},
		{name: "split_selection", doc: "Split the selections at the matches of a regex", keys: "S", run: func(a *App, _ int) {
			a.openRegexPrompt("split:", func(re *regexp.Regexp) {
				a.sel = selection.SplitMatches(a.buf, a.sel, re)
			})
		}},
		{name: "split_selection_on_newline", doc: "Split the selections into lines", keys: "A-s", run: func(a *App, _ int) {
			a.sel = selection.SplitNewline(a.buf, a.sel)
		}},
		{name: "keep_selections", doc: "Keep the selections that match a regex", keys: "K", run: func(a *App, _ int) {
			a.openRegexPrompt("keep:", func(re *regexp.Regexp) {
				sel, ok := selection.KeepMatches(a.buf, a.sel, re, false)
				a.applyOrNothing(sel, ok)
			})
		}},
		{name: "remove_selections", doc: "Remove the selections that match a regex", keys: "A-K", run: func(a *App, _ int) {
			a.openRegexPrompt("remove:", func(re *regexp.Regexp) {
				sel, ok := selection.KeepMatches(a.buf, a.sel, re, true)
				a.applyOrNothing(sel, ok)
			})
		}},
		{name: "match_prefix", keys: "m", prefix: true, run: func(a *App, n int) { a.pending, a.objCount = 'm', n }},
		{name: "select_textobject_inner", doc: "Select inside a pair, word or paragraph: mi( miw mim", keys: "m i", run: func(a *App, _ int) { a.pending = pendingInner }},
		{name: "select_textobject_around", doc: "Select around a pair, word or paragraph: ma( maw mam", keys: "m a", run: func(a *App, _ int) { a.pending = pendingAround }},

		// the space table
		{name: "space_prefix", keys: "space", prefix: true, run: func(a *App, _ int) { a.pending = ' ' }},
		{name: "file_picker", doc: "Open the file picker", keys: "space f", run: func(a *App, _ int) { a.openFilePicker() }},
		{name: "file_picker_in_current_directory", doc: "Open the file picker at the current working directory", keys: "space F", run: func(a *App, _ int) {
			a.picker = picker.New(".", picker.Files(".", picker.MaxFiles))
		}},
		// e: hidden -> shown and focused -> back to the text -> hidden
		{name: "file_tree", doc: "Open the file tree", keys: "space e", run: func(a *App, _ int) {
			if a.treeFocus {
				a.treeShown, a.treeFocus = false, false
				return
			}
			a.showTree()
		}},
		{name: "reveal_in_file_tree", doc: "Reveal the current file in the file tree", keys: "space E", run: func(a *App, _ int) {
			a.showTree()
			if a.path == "" {
				a.msg = message{text: "scratch buffer: no file to reveal", err: true}
				return
			}
			if !a.tree.Reveal(a.path) {
				a.msg = message{text: "not in the file tree: " + a.path, err: true}
			}
		}},
		{name: "jumplist_picker", doc: "Open the jumplist picker", keys: "space j", run: func(a *App, _ int) { a.jumpPicker() }},
		{name: "jump_backward", doc: "Jump back to the previous place", keys: "C-o", run: func(a *App, n int) { a.jumpBack(n) }},
		{name: "jump_forward", doc: "Jump forward to the next place", keys: "C-i", run: func(a *App, n int) { a.jumpForward(n) }},
		{name: "save_selection", doc: "Save the selection to the jumplist", keys: "C-s", run: func(a *App, _ int) { a.saveSelection() }},
		{name: "expand_selection", doc: "Grow the selection to the syntax node around it", keys: "A-o", run: func(a *App, _ int) { a.expandSelection() }},
		{name: "shrink_selection", doc: "Shrink the selection back, or to the first child node", keys: "A-i", run: func(a *App, _ int) { a.shrinkSelection() }},
		{name: "select_next_sibling", doc: "Select the next syntax sibling", keys: "A-n", run: func(a *App, _ int) { a.siblingSelection(true) }},
		{name: "select_prev_sibling", doc: "Select the previous syntax sibling", keys: "A-p", run: func(a *App, _ int) { a.siblingSelection(false) }},
		{name: "yank_to_clipboard", doc: "Yank the selections to the system clipboard", keys: "space y", run: func(a *App, _ int) {
			a.yank(register.Clipboard, false, true)
			a.leaveSelect()
		}},
		{name: "yank_main_selection_to_clipboard", doc: "Yank the primary selection to the system clipboard", keys: "space Y", run: func(a *App, _ int) {
			a.yank(register.Clipboard, true, true)
			a.leaveSelect()
		}},
		{name: "paste_clipboard_after", doc: "Paste the system clipboard after the selections", keys: "space p", run: func(a *App, _ int) {
			a.paste(register.Clipboard, true, 1)
		}},
		{name: "paste_clipboard_before", doc: "Paste the system clipboard before the selections", keys: "space P", run: func(a *App, _ int) {
			a.paste(register.Clipboard, false, 1)
		}},
		{name: "replace_selections_with_clipboard", doc: "Replace the selections with the system clipboard", keys: "space R", run: func(a *App, _ int) {
			a.replaceWithRegister(register.Clipboard, 1)
		}},
		{name: "shell_pipe", doc: "Replace the selections with a command's output", keys: "|", run: func(a *App, _ int) { a.shellPipe() }},
		{name: "shell_pipe_to", doc: "Run a command on the selections, discarding its output", keys: "A-|", run: func(a *App, _ int) { a.shellPipeTo() }},
		{name: "shell_insert_output", doc: "Insert a command's output before the selections", keys: "!", run: func(a *App, _ int) { a.shellInsert(false) }},
		{name: "shell_append_output", doc: "Append a command's output after the selections", keys: "A-!", run: func(a *App, _ int) { a.shellInsert(true) }},
		{name: "shell_keep_pipe", doc: "Keep the selections a command succeeds on", keys: "$", run: func(a *App, _ int) { a.shellKeep() }},
		{name: "theme_picker", doc: "Choose a theme, shown as you move", keys: "", typed: "", run: func(a *App, _ int) { a.themePicker() }},
		{name: "indent", doc: "Indent the selected lines", keys: ">", run: func(a *App, n int) { a.indent(true, n) }},
		{name: "unindent", doc: "Unindent the selected lines", keys: "<", run: func(a *App, n int) { a.indent(false, n) }},
		{name: "toggle_comments", doc: "Comment or uncomment the selected lines", keys: "space c", run: func(a *App, _ int) { a.toggleComment() }},
		{name: "toggle_block_comments", doc: "Wrap the selections in a block comment, or unwrap them", keys: "space C", run: func(a *App, _ int) { a.toggleBlockComment() }},
		{name: "search", doc: "Search for a regex", keys: "/", run: func(a *App, _ int) { a.openSearch(true) }},
		{name: "rsearch", doc: "Search backwards for a regex", keys: "?", run: func(a *App, _ int) { a.openSearch(false) }},
		{name: "search_next", doc: "Go to the next search match", keys: "n", run: func(a *App, _ int) { a.searchNext(true) }},
		{name: "search_prev", doc: "Go to the previous search match", keys: "N", run: func(a *App, _ int) { a.searchNext(false) }},
		{name: "search_selection", doc: "Search for the selection", keys: "*", run: func(a *App, _ int) { a.searchSelection() }},
		{name: "global_search", doc: "Search the project", keys: "space /", run: func(a *App, _ int) { a.globalSearch() }},
		{name: "next_diag_prefix", keys: "]", prefix: true, run: func(a *App, n int) { a.pending, a.objCount = ']', n }},
		{name: "prev_diag_prefix", keys: "[", prefix: true, run: func(a *App, n int) { a.pending, a.objCount = '[', n }},
		{name: "goto_next_diag", doc: "Go to the next diagnostic", keys: "] d", run: func(a *App, _ int) { a.gotoDiagnostic(true) }},
		{name: "goto_prev_diag", doc: "Go to the previous diagnostic", keys: "[ d", run: func(a *App, _ int) { a.gotoDiagnostic(false) }},
		{name: "goto_next_change", doc: "Go to the next change from the last commit", keys: "] g", run: func(a *App, n int) { a.gotoChange(true, n) }},
		{name: "goto_prev_change", doc: "Go to the previous change from the last commit", keys: "[ g", run: func(a *App, n int) { a.gotoChange(false, n) }},
		{name: "goto_first_change", doc: "Go to the first change from the last commit", keys: "[ G", run: func(a *App, _ int) { a.gotoEdgeChange(false) }},
		{name: "goto_last_change", doc: "Go to the last change from the last commit", keys: "] G", run: func(a *App, _ int) { a.gotoEdgeChange(true) }},
		{name: "goto_next_buffer", doc: "Go to the next buffer", keys: "g n", run: func(a *App, n int) { a.cycle(n) }},
		{name: "goto_previous_buffer", doc: "Go to the previous buffer", keys: "g p", run: func(a *App, n int) { a.cycle(-n) }},
		{name: "goto_last_accessed_file", doc: "Go to the last accessed buffer", keys: "g a", run: func(a *App, _ int) { a.switchTo(a.prev) }},
		{name: "buffer_picker", doc: "Open the buffer picker", keys: "space b", run: func(a *App, _ int) { a.bufferPicker() }},
		{name: "changed_file_picker", doc: "Open the changed file picker", keys: "space g", run: func(a *App, _ int) { a.changedFilePicker() }},
		{name: "goto_definition", doc: "Go to the definition", keys: "g d", run: func(a *App, _ int) { a.gotoLSP(lsp.Definition) }},
		{name: "goto_declaration", doc: "Go to the declaration", keys: "g D", run: func(a *App, _ int) { a.gotoLSP(lsp.Declaration) }},
		{name: "goto_type_definition", doc: "Go to the type definition", keys: "g y", run: func(a *App, _ int) { a.gotoLSP(lsp.TypeDefinition) }},
		{name: "goto_implementation", doc: "Go to the implementation", keys: "g i", run: func(a *App, _ int) { a.gotoLSP(lsp.Implementation) }},
		{name: "goto_reference", doc: "Go to the references", keys: "g r", run: func(a *App, _ int) { a.gotoLSP(lsp.References) }},
		{name: "code_action", doc: "Perform a code action", keys: "space a", run: func(a *App, _ int) { a.codeActions() }},
		{name: "rename_symbol", doc: "Rename the symbol under the cursor", keys: "space r", run: func(a *App, _ int) { a.rename() }},
		{name: "symbol_picker", doc: "List the file's symbols", keys: "space s", run: func(a *App, _ int) { a.symbolPicker() }},
		{name: "workspace_symbol_picker", doc: "Search the project's symbols", keys: "space S", run: func(a *App, _ int) { a.workspaceSymbolPicker() }},
		{name: "workspace_diagnostics_picker", doc: "List the project's diagnostics", keys: "space D", run: func(a *App, _ int) { a.workspaceDiagnostics() }},
		{name: "hover", doc: "Show the documentation of the symbol", keys: "space k", run: func(a *App, _ int) { a.hover() }},
		{name: "diagnostics_picker", doc: "List the file's diagnostics", keys: "space d", run: func(a *App, _ int) { a.diagnosticsPicker() }},
		{name: "command_palette", doc: "Open the command palette", keys: "space ?", run: func(a *App, _ int) { a.openPalette() }},

		{name: "command_mode", doc: "Enter a command", keys: ":", run: func(a *App, _ int) { a.mode = mode.Command }},

		// typed commands: the palette runs them as they are, or opens the
		// command line for the ones that want a file name
		{name: ":write", doc: "Write changes to disk", typed: "write"},
		{name: ":write-quit", doc: "Write changes to disk and quit", typed: "wq"},
		{name: ":quit", doc: "Close the window, or quit from the last one", typed: "quit"},
		{name: ":quit!", doc: "Close the window, discarding unsaved changes", typed: "quit!"},
		{name: ":toggle-soft-wrap", doc: "Draw long lines on several rows, or on one", typed: "toggle-soft-wrap"},
		{name: ":tutor", doc: "Open the tutorial", typed: "tutor"},
		{name: ":reload", doc: "Discard changes and reload from the source file", typed: "reload"},
		{name: ":open", doc: "Open a file: :open <path>", run: func(a *App, _ int) {
			a.mode, a.cmdline = mode.Command, "open "
		}},
	}
	commands = append(commands, syntaxMotions()...)
	commands = append(commands, foldCommands()...)
	commands = append(commands, smallCommands()...)
	commands = append(commands, windowCommands()...)
	for i := range commands {
		if k := commands[i].keys; k != "" {
			bindings[k] = &commands[i]
		}
	}
}

// openPalette opens the command palette: a picker over every command with
// a doc, name and keys on the line, so typing finds either.
func (a *App) openPalette() {
	var items []string
	nameW, keysW := 0, 0
	var list []command
	for _, c := range commands {
		if c.prefix || c.doc == "" {
			continue
		}
		list = append(list, c)
		nameW = max(nameW, len(c.name))
		keysW = max(keysW, len(keysLabel(c.keys)))
	}
	byText := map[string]command{}
	for _, c := range list {
		line := fmt.Sprintf("%-*s  %-*s  %s", nameW, c.name, keysW, keysLabel(c.keys), c.doc)
		byText[line] = c
		items = append(items, line)
	}
	a.picker = picker.NewList(items)
	a.hooks.onPick = func(line string) (quit bool) {
		c, ok := byText[line]
		if !ok {
			return false
		}
		if c.typed != "" {
			return a.runCommand(c.typed)
		}
		c.run(a, 1)
		return false
	}
}

// keysLabel is the keys column of the palette: "space f", "A-d" as Alt-d.
func keysLabel(keys string) string {
	return strings.ReplaceAll(strings.ReplaceAll(keys, "A-", "Alt-"), "C-", "Ctrl-")
}
