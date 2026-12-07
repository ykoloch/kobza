package main

import (
	"fmt"
	"regexp"

	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/selection"
	"github.com/ykoloch/kobza/internal/text"
)

// openRegexPrompt reads a regex in the command line under label and
// hands it to run once Enter is pressed; a bad regex is an error message.
func (a *App) openRegexPrompt(label string, run func(*regexp.Regexp)) {
	a.openPromptWith(label, selection.Compile, run)
}

// openPromptWith is openRegexPrompt for another way of compiling.
func (a *App) openPromptWith(label string, compile func(string) (*regexp.Regexp, error), run func(*regexp.Regexp)) {
	a.mode = mode.Command
	a.prompt = label
	a.onPrompt = func(line string) {
		re, err := compile(line)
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
