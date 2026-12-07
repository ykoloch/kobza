package main

import (
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/edit"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/motion"
	"github.com/ykoloch/kobza/internal/render"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/tree"
)

// maxCount caps the count, like Helix: a held digit can't overflow it.
const maxCount = 100_000_000

func (a *App) handleKey(ev *tcell.EventKey) (quit bool) {
	// a message lives until the next key
	a.msg = message{}
	// Ctrl+D and Ctrl+U scroll an open hover box; any other key closes it
	if a.hoverLines != nil && (ev.Key() == tcell.KeyCtrlD || ev.Key() == tcell.KeyCtrlU) {
		step := 7
		if ev.Key() == tcell.KeyCtrlU {
			step = -7
		}
		a.hoverTop = min(max(a.hoverTop+step, 0), max(len(a.hoverLines)-14, 0))
		return false
	}
	a.hoverLines = nil

	// an open picker takes every key, Esc included
	if a.picker != nil {
		return a.pickerKey(ev)
	}

	// the focused tree takes its own keys; space and ':' go on as usual
	if a.treeFocus && a.mode == mode.Normal && a.pending == 0 && a.treeKey(ev) {
		return false
	}

	// Esc: one rule, back to a clean normal from anything
	if ev.Key() == tcell.KeyEsc {
		// Esc closes an open completion popup (a previewed candidate goes
		// back out of the text) and leaves insert in the same press
		a.cancelCompletion()
		a.dropCompletion(true)
		a.sig = nil
		a.snip = nil
		a.mode = mode.Normal
		a.count = 0
		a.pending = 0
		a.cmdline = ""
		a.cancelPrompt()
		a.insertSaved = false
		return false
	}

	// in insert a rune, Enter or Tab is text, not a command, and Backspace
	// cuts the rune before the cursor; any other key is ignored for now
	if a.mode == mode.Insert {
		if a.lc != nil && a.completionKey(ev) {
			return false
		}
		if a.snippetKey(ev) {
			return false
		}
		if ev.Key() == tcell.KeyCtrlX {
			a.completeNow()
			return false
		}
		// typing or deleting over a previewed candidate keeps it first
		if a.lc != nil && a.lc.previewing {
			switch ev.Key() {
			case tcell.KeyRune, tcell.KeyBackspace, tcell.KeyBackspace2:
				a.acceptCompletion()
			}
		}
		switch ev.Key() {
		case tcell.KeyRune, tcell.KeyEnter, tcell.KeyTab, tcell.KeyBackspace, tcell.KeyBackspace2,
			tcell.KeyDelete, tcell.KeyCtrlD, tcell.KeyCtrlW, tcell.KeyCtrlU, tcell.KeyCtrlK:
			a.checkpointInsert()
		}
		// Alt+d cuts the next word, Alt+Backspace the one before
		if alt := ev.Modifiers()&tcell.ModAlt != 0; alt {
			switch {
			case ev.Key() == tcell.KeyRune && ev.Rune() == 'd':
				a.editRanges(edit.DeleteWordForward)
			case ev.Key() == tcell.KeyBackspace || ev.Key() == tcell.KeyBackspace2:
				a.editRanges(edit.DeleteWordBack)
			}
			a.lc = nil
			return false
		}
		switch ev.Key() {
		case tcell.KeyDelete, tcell.KeyCtrlD:
			a.lc = nil
			a.editRanges(edit.DeleteForward)
		case tcell.KeyCtrlW:
			a.lc = nil
			a.editRanges(edit.DeleteWordBack)
		case tcell.KeyCtrlU:
			a.lc = nil
			a.editRanges(edit.DeleteToLineStart)
		case tcell.KeyCtrlK:
			a.lc = nil
			a.editRanges(edit.DeleteToLineEnd)
		case tcell.KeyLeft:
			a.lc = nil
			a.moveInsert(motion.Left)
		case tcell.KeyRight:
			a.lc = nil
			a.moveInsert(motion.Right)
		case tcell.KeyUp:
			a.moveInsert(a.vertical(-1))
		case tcell.KeyDown:
			a.moveInsert(a.vertical(1))
		case tcell.KeyHome:
			a.lc = nil
			a.moveInsert(motion.LineStart)
		case tcell.KeyEnd:
			a.lc = nil
			a.moveInsert(motion.LineEnd)
		case tcell.KeyRune:
			if a.cfg.AutoPairs() {
				ch := ev.Rune()
				unit := a.indentStyle().Unit
				a.editRanges(func(buf *text.Buffer, r text.Range) text.Range { return edit.TypePair(buf, r, ch, unit) })
			} else {
				a.insertAtCursors(string(ev.Rune()))
			}
			a.completionTyped(ev.Rune())
			a.signatureTyped(ev.Rune())
		case tcell.KeyEnter:
			a.lc = nil
			st := a.indentStyle()
			a.editRanges(func(buf *text.Buffer, r text.Range) text.Range { return edit.NewlineIn(buf, r, st) })
		case tcell.KeyTab:
			a.insertAtCursors("\t")
		// terminals send Backspace as ^H or as DEL
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if a.cfg.AutoPairs() {
				a.editRanges(edit.BackspacePair)
			} else {
				a.editRanges(edit.Backspace)
			}
			a.completionBackspaced()
		}
		return false
	}

	// in the command line a rune is typed, Backspace cuts one rune (on an
	// empty line it closes it, like Helix), Enter runs it; the rest is ignored
	if a.mode == mode.Command {
		if a.commandLineKey(ev) {
			return false
		}
		// typing ends a completion: its list was for what was typed before
		if k := ev.Key(); k == tcell.KeyRune || k == tcell.KeyBackspace || k == tcell.KeyBackspace2 {
			a.comp = nil
		}
		switch ev.Key() {
		case tcell.KeyRune:
			a.cmdline += string(ev.Rune())
			a.promptTyped()
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if a.cmdline == "" {
				a.mode = mode.Normal
				a.cancelPrompt()
				break
			}
			_, size := utf8.DecodeLastRuneInString(a.cmdline)
			a.cmdline = a.cmdline[:len(a.cmdline)-size]
			a.promptTyped()
		case tcell.KeyEnter:
			// the previewed theme is kept: nothing to bring back on a later Esc
			a.dropCompletion(false)
			line := a.cmdline
			a.cmdline = ""
			a.mode = mode.Normal
			if a.prompt.onEnter != nil {
				run := a.prompt.onEnter
				a.cancelPrompt() // the preview off: run starts from the real selection
				run(line)
				return false
			}
			return a.runCommand(line)
		}
		return false
	}

	// Ctrl+D and Ctrl+U scroll half the text area and take the cursor
	// along; view.Scroll then restores the margins around it
	switch ev.Key() {
	// Ctrl+C comments, as in Helix
	case tcell.KeyCtrlC:
		a.count, a.pending = 0, 0
		a.toggleComment()
		return false
	case tcell.KeyCtrlD, tcell.KeyCtrlU:
		a.count, a.pending = 0, 0
		a.halfPage(ev.Key() == tcell.KeyCtrlD)
		return false
	// C-w waits for a window command
	case tcell.KeyCtrlW:
		a.count, a.pending = 0, pendingWindow
		return false
	// C-o and C-i (the Tab key) walk the jumplist, C-s saves the selection
	case tcell.KeyCtrlO, tcell.KeyTab, tcell.KeyCtrlS:
		// r and the like take Tab as their char
		if ev.Key() == tcell.KeyTab && a.pending != 0 {
			break
		}
		n := max(a.count, 1)
		a.count, a.pending = 0, 0
		switch ev.Key() {
		case tcell.KeyCtrlO:
			a.jumpBack(n)
		case tcell.KeyTab:
			a.jumpForward(n)
		default:
			a.saveSelection()
		}
		return false
	case tcell.KeyCtrlF, tcell.KeyCtrlB, tcell.KeyPgDn, tcell.KeyPgUp:
		a.count, a.pending = 0, 0
		a.page(ev.Key() == tcell.KeyCtrlF || ev.Key() == tcell.KeyPgDn)
		return false
	}
	// the arrow keys are h j k l, Home and End are gh and gl
	if name, ok := arrowKeys[ev.Key()]; ok && a.pending == 0 {
		n := max(a.count, 1)
		a.count = 0
		if cmd, ok := bindings[name]; ok {
			cmd.run(a, n)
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
	key := ev.Rune()
	alt := ev.Modifiers()&tcell.ModAlt != 0

	// f, t, F and T wait for the char to look for
	if a.pending != 0 && strings.ContainsRune(findKinds, a.pending) {
		kind, n := a.pending, max(a.objCount, 1)
		a.pending, a.objCount = 0, 0
		if ev.Key() == tcell.KeyRune {
			a.findChar(kind, ev.Rune(), n)
		}
		return false
	}
	// ms, md and mr wait for their pair chars
	if a.pending >= pendingSurAdd && a.pending <= pendingSurNew {
		step := a.pending
		a.pending = 0
		a.surround(step, key)
		return false
	}

	// mi and ma wait for the object's char: mi( , ma' , miw
	if a.pending == pendingInner || a.pending == pendingAround {
		around := a.pending == pendingAround
		a.pending = 0
		count := a.objCount
		a.objCount = 0
		a.selectObject(key, around, count)
		return false
	}

	// the key after a prefix is read in the prefix's own table; an unknown
	// one cancels, never falling through to a plain command or the count
	if a.pending != 0 {
		prefix := prefixes[a.pending]
		a.pending = 0
		if cmd, ok := bindings[prefix+" "+keyName(key, alt)]; ok {
			cmd.run(a, max(a.objCount, 1))
		}
		// mi and ma go on to wait for the object's char, which takes the count
		if a.pending == 0 {
			a.objCount = 0
		}
		return false
	}

	// a digit starts or continues the count; a lone '0' doesn't start one
	if key >= '0' && key <= '9' && !alt && (key != '0' || a.count != 0) {
		next := a.count*10 + int(key-'0')
		if next > maxCount {
			return false
		}
		a.count = next
		return false
	}

	// any other key takes the count: it lives for one command only
	n := max(a.count, 1)
	a.counted = a.count != 0
	a.count = 0

	// an unbound key does nothing
	if cmd, ok := bindings[keyName(key, alt)]; ok {
		cmd.run(a, n)
	}
	return false
}

// halfPage scrolls half the text area and takes the cursor along; no
// further than the last line at the bottom of the screen.
func (a *App) halfPage(down bool) {
	half := max(a.height/2, 1)
	if down {
		rows := a.folds.Visible(a.buf.LineCount()-1) + 1 // lines on the screen
		a.top = a.folds.LineAt(min(a.folds.Visible(a.top)+half, max(rows-a.height, 0)))
		a.sel = a.sel.Transform(func(r text.Range) text.Range { return motion.Repeat(a.vertical(1), a.buf, r, half) })
		return
	}
	a.top = a.folds.LineAt(max(a.folds.Visible(a.top)-half, 0))
	a.sel = a.sel.Transform(func(r text.Range) text.Range { return motion.Repeat(a.vertical(-1), a.buf, r, half) })
}

// change cuts the selections and starts typing in their place; the cut
// and the typing are one undo step.
func (a *App) change() {
	a.checkpointInsert()
	a.editRanges(edit.Delete)
	a.mode = mode.Insert
}

// spaceMenu is what the hint box shows while space waits for its key,
// read from the key table; e's row says what e will do to the tree now.
func (a *App) spaceMenu() *render.Info {
	e := "Open file tree"
	switch {
	case a.treeFocus:
		e = "Close file tree"
	case a.treeShown:
		e = "Focus file tree"
	}
	info := &render.Info{Title: "Space"}
	for _, c := range commands {
		key, ok := strings.CutPrefix(c.keys, "space ")
		if !ok {
			continue
		}
		doc := c.doc
		if key == "e" {
			doc = e
		}
		info.Rows = append(info.Rows, [2]string{key, doc})
	}
	return info
}

// showTree shows the tree, rereading the disk, and gives it focus; the
// first time it's built over the workspace root.
func (a *App) showTree() {
	if a.tree == nil {
		a.tree = tree.New(a.root())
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
	if a.tree.Filtering() {
		return a.treeFilterKey(ev)
	}
	switch ev.Key() {
	// C-w goes on as usual: its window commands lead out of the tree
	case tcell.KeyCtrlW:
		return false
	// Esc drops a filter first, then gives focus back to the text
	case tcell.KeyEsc:
		if a.tree.FilterActive() {
			a.tree.ClearFilter()
			break
		}
		a.treeFocus = false
	case tcell.KeyDown, tcell.KeyCtrlN:
		a.tree.Move(1)
	case tcell.KeyUp, tcell.KeyCtrlP:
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
		// H closes every folder
		case 'H':
			a.tree.CollapseAll()
		case 'l':
			a.treeOpen(a.tree.Expand)
		// / starts a fuzzy filter over every file, or goes back to typing
		// into the one that is there
		case '/':
			if a.tree.FilterActive() {
				a.tree.EditFilter()
			} else {
				a.tree.StartFilter()
			}
		}
	}
	return true
}

// treeFilterKey handles a key while the filter takes typing: runes and
// Backspace edit the query, the arrows and Ctrl+N/P move through the
// matches, Enter opens a file (on a folder it keeps the filter and stops
// typing), Esc drops the filter. Every key is swallowed.
func (a *App) treeFilterKey(ev *tcell.EventKey) bool {
	switch ev.Key() {
	case tcell.KeyEsc:
		a.tree.ClearFilter()
	case tcell.KeyEnter:
		if r, ok := a.tree.Selected(); ok && !r.Dir {
			a.treeOpen(a.tree.Toggle)
			break
		}
		a.tree.AcceptFilter()
	case tcell.KeyDown, tcell.KeyCtrlN, tcell.KeyTab:
		a.tree.Move(1)
	case tcell.KeyUp, tcell.KeyCtrlP, tcell.KeyBacktab:
		a.tree.Move(-1)
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		a.tree.FilterBackspace()
	case tcell.KeyRune:
		a.tree.FilterType(ev.Rune())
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
		// the filter was for finding this file
		if a.tree.FilterActive() {
			a.tree.ClearFilter()
		}
	}
}

// pickerKey handles a key while the picker is open: typing filters,
// arrows, Tab and Ctrl+N/P move, Enter opens the file, Esc closes.
func (a *App) pickerKey(ev *tcell.EventKey) (quit bool) {
	switch ev.Key() {
	case tcell.KeyEsc, tcell.KeyCtrlC:
		cancel := a.hooks.onCancel
		a.closePicker()
		if cancel != nil {
			cancel()
		}
	case tcell.KeyEnter:
		sel, ok := a.picker.Selected()
		root := a.picker.Root
		onPick := a.hooks.onPick
		a.closePicker()
		if !ok {
			return false
		}
		a.pushJump() // where the picker was opened from
		// a palette hands the line to its command, a file picker opens it
		if onPick != nil {
			return onPick(sel)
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
	if a.picker != nil && a.picker.Dynamic() && a.hooks.onQuery != nil && (ev.Key() == tcell.KeyRune || ev.Key() == tcell.KeyBackspace || ev.Key() == tcell.KeyBackspace2) {
		a.hooks.onQuery(a.picker.Query())
	}
	if a.picker != nil && a.hooks.onMove != nil {
		if sel, ok := a.picker.Selected(); ok {
			a.hooks.onMove(sel)
		}
	}
	return false
}

// closePicker closes the picker and drops what was set up for it.
func (a *App) closePicker() {
	a.picker, a.hooks.onPick, a.hooks.onMove, a.hooks.onCancel, a.hooks.onQuery = nil, nil, nil, nil, nil
}

// arrowKeys are the keys that do what a letter does in normal mode.
var arrowKeys = map[tcell.Key]string{
	tcell.KeyLeft: "h", tcell.KeyRight: "l", tcell.KeyUp: "k", tcell.KeyDown: "j",
	tcell.KeyHome: "g h", tcell.KeyEnd: "g l",
}

// moveInsert moves every cursor in insert mode: the cursor is a point
// between runes there, so the motion's head is where it goes.
func (a *App) moveInsert(m motion.Motion) {
	a.sel = a.sel.Transform(func(r text.Range) text.Range {
		moved := m(a.buf, text.Range{Anchor: r.Head, Head: r.Head, GoalCol: r.GoalCol, HasGoal: r.HasGoal})
		return text.Range{Anchor: moved.Head, Head: moved.Head, GoalCol: moved.GoalCol, HasGoal: moved.HasGoal}
	})
}
