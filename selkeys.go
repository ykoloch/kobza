package main

import (
	"fmt"
	"regexp"

	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/selection"
	"github.com/ykoloch/kobza/internal/text"
)

// selectionKey is the normal-mode keys that reshape a multiple selection,
// the same as in Helix; a key not here does nothing.
func (a *App) selectionKey(key rune, n int) {
	switch key {
	// C copies each cursor to the line below, a count times
	case 'C':
		a.sel = selection.CopyOnLine(a.buf, a.sel, true, n)
	// , keeps only the primary selection, ( and ) make another one primary
	case ',':
		a.sel = a.sel.KeepPrimary()
	case '(':
		a.sel = a.sel.RotatePrimary(-n)
	case ')':
		a.sel = a.sel.RotatePrimary(n)
	// % selects the whole buffer
	case '%':
		a.sel = selection.SelectAll(a.buf)
	// s selects the regex's matches inside the selection, S splits it at
	// them, K keeps the selections that match
	case 's':
		a.openRegexPrompt("select:", func(re *regexp.Regexp) {
			sel, ok := selection.SelectMatches(a.buf, a.sel, re)
			a.applyOrNothing(sel, ok)
		})
	case 'S':
		a.openRegexPrompt("split:", func(re *regexp.Regexp) {
			a.sel = selection.SplitMatches(a.buf, a.sel, re)
		})
	case 'K':
		a.openRegexPrompt("keep:", func(re *regexp.Regexp) {
			sel, ok := selection.KeepMatches(a.buf, a.sel, re, false)
			a.applyOrNothing(sel, ok)
		})
	}
}

// altKey is the Alt chords of the same family.
func (a *App) altKey(key rune, n int) {
	switch key {
	// Alt-C copies each cursor to the line above
	case 'C':
		a.sel = selection.CopyOnLine(a.buf, a.sel, false, n)
	// Alt-, drops the primary selection
	case ',':
		if sel, ok := a.sel.RemovePrimary(); ok {
			a.sel = sel
		} else {
			a.msg = message{text: "no selections remaining", err: true}
		}
	// Alt-s makes a selection per line, Alt-K drops the ones that match
	case 's':
		a.sel = selection.SplitNewline(a.buf, a.sel)
	case 'K':
		a.openRegexPrompt("remove:", func(re *regexp.Regexp) {
			sel, ok := selection.KeepMatches(a.buf, a.sel, re, true)
			a.applyOrNothing(sel, ok)
		})
	}
}

// openRegexPrompt reads a regex in the command line under label and
// hands it to run once Enter is pressed; a bad regex is an error message.
func (a *App) openRegexPrompt(label string, run func(*regexp.Regexp)) {
	a.mode = mode.Command
	a.prompt = label
	a.onPrompt = func(line string) {
		re, err := selection.Compile(line)
		if err != nil {
			a.msg = message{text: fmt.Sprintf("bad regex: %v", err), err: true}
			return
		}
		run(re)
	}
}

// closePrompt returns the command line to plain ':' commands.
func (a *App) closePrompt() {
	a.prompt, a.onPrompt = "", nil
}

// applyOrNothing takes a regex command's result, or says nothing was
// left and keeps the selection.
func (a *App) applyOrNothing(sel text.Selection, ok bool) {
	if !ok {
		a.msg = message{text: "nothing selected", err: true}
		return
	}
	a.sel = sel
}
