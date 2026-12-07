package main

import (
	"path/filepath"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/edit"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/motion"
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/render"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/tree"
)

// maxCount caps the count, like Helix: a held digit can't overflow it.
const maxCount = 100_000_000

func (a *App) handleKey(ev *tcell.EventKey) (quit bool) {
	// a message lives until the next key
	a.msg = message{}

	// an open picker takes every key, Esc included
	if a.picker != nil {
		a.pickerKey(ev)
		return false
	}

	// the focused tree takes its own keys; space and ':' go on as usual
	if a.treeFocus && a.mode == mode.Normal && a.pending == 0 && a.treeKey(ev) {
		return false
	}

	// Esc: one rule, back to a clean normal from anything
	if ev.Key() == tcell.KeyEsc {
		a.mode = mode.Normal
		a.count = 0
		a.pending = 0
		a.cmdline = ""
		a.insertSaved = false
		return false
	}

	// in insert a rune, Enter or Tab is text, not a command, and Backspace
	// cuts the rune before the cursor; any other key is ignored for now
	if a.mode == mode.Insert {
		switch ev.Key() {
		case tcell.KeyRune, tcell.KeyEnter, tcell.KeyTab, tcell.KeyBackspace, tcell.KeyBackspace2:
			a.checkpointInsert()
		}
		switch ev.Key() {
		case tcell.KeyRune:
			a.sel = edit.Insert(a.buf, a.sel, string(ev.Rune()))
		case tcell.KeyEnter:
			a.sel = edit.Insert(a.buf, a.sel, "\n")
		case tcell.KeyTab:
			a.sel = edit.Insert(a.buf, a.sel, "\t")
		// terminals send Backspace as ^H or as DEL
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			a.sel = edit.Backspace(a.buf, a.sel)
		}
		return false
	}

	// in the command line a rune is typed, Backspace cuts one rune (on an
	// empty line it closes it, like Helix), Enter runs it; the rest is ignored
	if a.mode == mode.Command {
		switch ev.Key() {
		case tcell.KeyRune:
			a.cmdline += string(ev.Rune())
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if a.cmdline == "" {
				a.mode = mode.Normal
				break
			}
			_, size := utf8.DecodeLastRuneInString(a.cmdline)
			a.cmdline = a.cmdline[:len(a.cmdline)-size]
		case tcell.KeyEnter:
			line := a.cmdline
			a.cmdline = ""
			a.mode = mode.Normal
			return a.runCommand(line)
		}
		return false
	}

	// Ctrl+D and Ctrl+U scroll half the text area and take the cursor
	// along; view.Scroll then restores the margins around it
	switch ev.Key() {
	case tcell.KeyCtrlD, tcell.KeyCtrlU:
		a.count, a.pending = 0, 0
		half := max(a.height/2, 1)
		if ev.Key() == tcell.KeyCtrlD {
			// no further than the last line at the bottom of the screen
			a.top = min(a.top+half, max(a.buf.LineCount()-a.height, 0))
			a.sel = motion.Repeat(motion.Down, a.buf, a.sel, half)
		} else {
			a.top = max(a.top-half, 0)
			a.sel = motion.Repeat(motion.Up, a.buf, a.sel, half)
		}
		return false
	}

	// r waits for a rune, Enter or Tab and replaces the selection with it;
	// any other key cancels
	if a.pending == 'r' {
		a.pending = 0
		switch {
		case ev.Key() == tcell.KeyRune:
			a.replace(string(ev.Rune()))
		case ev.Key() == tcell.KeyEnter:
			a.replace("\n")
		case ev.Key() == tcell.KeyTab:
			a.replace("\t")
		}
		return false
	}

	// tcell gives control keys a fake rune (Ctrl+D is 'd'): not commands;
	// one cancels a prefix, so the space menu doesn't hang on Enter
	if ev.Key() != tcell.KeyRune {
		a.pending = 0
		return false
	}

	// the key after a prefix is read in the prefix's own table; an unknown
	// one cancels, never falling through to a plain command or the count
	if a.pending == ' ' {
		a.pending = 0
		a.spaceKey(ev.Rune())
		return false
	}
	if a.pending != 0 {
		a.pending = 0
		switch ev.Rune() {
		// gl, gh and gs select along the line: to its end, its start, its
		// first non-blank
		case 'l':
			a.sel = motion.LineEnd(a.buf, a.sel)
		case 'h':
			a.sel = motion.LineStart(a.buf, a.sel)
		case 's':
			a.sel = motion.FirstNonBlank(a.buf, a.sel)
		// gg and ge jump to the first and the last line
		case 'g':
			a.sel = motion.FileStart(a.buf, a.sel)
		case 'e':
			a.sel = motion.LastLine(a.buf, a.sel)
		}
		return false
	}

	// a digit starts or continues the count; a lone '0' doesn't start one
	key := ev.Rune()
	if key >= '0' && key <= '9' && (key != '0' || a.count != 0) {
		next := a.count*10 + int(key-'0')
		if next > maxCount {
			return false
		}
		a.count = next
		return false
	}

	// any other key takes the count: it lives for one command only
	n := max(a.count, 1)
	a.count = 0

	switch key {
	// navigation repeats; word objects span the whole way (3w = 3 words)
	case 'h':
		a.sel = motion.Repeat(motion.Left, a.buf, a.sel, n)
	case 'l':
		a.sel = motion.Repeat(motion.Right, a.buf, a.sel, n)
	case 'j':
		a.sel = motion.Repeat(motion.Down, a.buf, a.sel, n)
	case 'k':
		a.sel = motion.Repeat(motion.Up, a.buf, a.sel, n)
	case 'w':
		a.sel = motion.Span(motion.NextWordStart, a.buf, a.sel, n)
	case 'b':
		a.sel = motion.Span(motion.PrevWordStart, a.buf, a.sel, n)
	case 'e':
		a.sel = motion.Span(motion.NextWordEnd, a.buf, a.sel, n)
	case ';':
		a.sel = motion.Deselect(a.buf, a.sel)
	// verbs act on the selection: 3wd deletes the three words 3w made
	case 'd':
		a.checkpoint()
		a.sel = edit.Delete(a.buf, a.sel)
	// r replaces every rune of the selection with the next key
	case 'r':
		a.pending = 'r'
	// c replaces the selection: cut it, then type; the cut and the typing
	// are one undo step
	case 'c':
		a.checkpointInsert()
		a.sel = edit.Delete(a.buf, a.sel)
		a.mode = mode.Insert
	// u steps back in history, U forward
	case 'u':
		a.undo()
	case 'U':
		a.redo()
	// i inserts before the selection: it collapses to its start
	case 'i':
		a.mode = mode.Insert
		from := a.sel.From()
		a.sel = text.Range{Anchor: from, Head: from}
	// a inserts after the selection: it collapses to its end; an empty
	// cursor steps past its rune, but not past '\n' onto the next line
	case 'a':
		a.mode = mode.Insert
		end := a.sel.MinWidth1(a.buf).To()
		if r, _ := a.buf.RuneAt(a.sel.Head); a.sel.Anchor == a.sel.Head && r == '\n' {
			end = a.sel.Head
		}
		a.sel = text.Range{Anchor: end, Head: end}
	// A and I insert at the line's end and first non-blank: gl then a,
	// gs then i, each collapsing the path its motion selected
	case 'A':
		a.mode = mode.Insert
		end := motion.LineEnd(a.buf, a.sel).To()
		a.sel = text.Range{Anchor: end, Head: end}
	case 'I':
		a.mode = mode.Insert
		target := motion.FirstNonBlank(a.buf, a.sel).From()
		a.sel = text.Range{Anchor: target, Head: target}
	// o and O open a line below or above, indented like this one
	case 'o':
		a.mode = mode.Insert
		a.checkpointInsert()
		a.sel = edit.OpenBelow(a.buf, a.sel)
	case 'O':
		a.mode = mode.Insert
		a.checkpointInsert()
		a.sel = edit.OpenAbove(a.buf, a.sel)
	// g waits for a second key: gl, gh, gs, gg, ge
	case 'g':
		a.pending = 'g'
	// space opens the menu of pickers: space f
	case ' ':
		a.pending = ' '
	// : opens the command line in the footer's bottom row
	case ':':
		a.mode = mode.Command
	}
	return false
}

// spaceMenu is what the hint box shows while space waits for its key;
// e's row says what e will do to the tree right now.
func (a *App) spaceMenu() *render.Info {
	e := "Open file tree"
	switch {
	case a.treeFocus:
		e = "Close file tree"
	case a.treeShown:
		e = "Focus file tree"
	}
	return &render.Info{
		Title: "Space",
		Rows: [][2]string{
			{"f", "Open file picker"},
			{"F", "Open file picker at current working directory"},
			{"e", e},
			{"E", "Reveal current file in file tree"},
		},
	}
}

// spaceKey runs the key after space: the file pickers and the tree.
func (a *App) spaceKey(key rune) {
	switch key {
	case 'f':
		root := picker.Workspace(".")
		a.picker = picker.New(root, picker.Files(root, picker.MaxFiles))
	case 'F':
		a.picker = picker.New(".", picker.Files(".", picker.MaxFiles))
	// e: hidden -> shown and focused -> back to the text -> hidden
	case 'e':
		if a.treeFocus {
			a.treeShown, a.treeFocus = false, false
			return
		}
		a.showTree()
	case 'E':
		a.showTree()
		if a.path == "" {
			a.msg = message{text: "scratch buffer: no file to reveal", err: true}
			return
		}
		if !a.tree.Reveal(a.path) {
			a.msg = message{text: "not in the file tree: " + a.path, err: true}
		}
	}
}

// showTree shows the tree, rereading the disk, and gives it focus; the
// first time it's built over the workspace root.
func (a *App) showTree() {
	if a.tree == nil {
		a.tree = tree.New(picker.Workspace("."))
	} else {
		a.tree.Refresh()
	}
	a.treeShown, a.treeFocus = true, true
}

// treeKey handles a key while the tree has focus: j/k move, l opens a
// folder, Enter toggles one, h closes one or goes up to the parent; on a
// file both open it. Esc gives focus back to the text. False leaves the
// key to the usual routing: space and ':' only, the rest is swallowed so
// no edit lands on text the eye isn't on.
func (a *App) treeKey(ev *tcell.EventKey) bool {
	switch ev.Key() {
	case tcell.KeyEsc:
		a.treeFocus = false
	case tcell.KeyDown:
		a.tree.Move(1)
	case tcell.KeyUp:
		a.tree.Move(-1)
	case tcell.KeyLeft:
		a.tree.Collapse()
	case tcell.KeyRight:
		a.treeOpen(a.tree.Expand)
	case tcell.KeyEnter:
		a.treeOpen(a.tree.Toggle)
	case tcell.KeyRune:
		switch ev.Rune() {
		case ' ', ':':
			return false
		case 'j':
			a.tree.Move(1)
		case 'k':
			a.tree.Move(-1)
		case 'h':
			a.tree.Collapse()
		case 'l':
			a.treeOpen(a.tree.Expand)
		}
	}
	return true
}

// treeOpen runs onDir on a folder; a file opens in the buffer, and focus
// goes back to the text unless open refused.
func (a *App) treeOpen(onDir func()) {
	r, ok := a.tree.Selected()
	if !ok {
		return
	}
	if r.Dir {
		onDir()
		return
	}
	a.open(cwdRelative(r.Path))
	if !a.msg.err {
		a.treeFocus = false
	}
}

// pickerKey handles a key while the picker is open: typing filters,
// arrows, Tab and Ctrl+N/P move, Enter opens the file, Esc closes.
func (a *App) pickerKey(ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyEsc, tcell.KeyCtrlC:
		a.picker = nil
	case tcell.KeyEnter:
		sel, ok := a.picker.Selected()
		root := a.picker.Root
		a.picker = nil
		if !ok {
			return
		}
		a.open(cwdRelative(filepath.Join(root, sel)))
	case tcell.KeyDown, tcell.KeyCtrlN, tcell.KeyTab:
		a.picker.Move(1)
	case tcell.KeyUp, tcell.KeyCtrlP, tcell.KeyBacktab:
		a.picker.Move(-1)
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		a.picker.Backspace()
	case tcell.KeyRune:
		a.picker.Type(ev.Rune())
	}
}
