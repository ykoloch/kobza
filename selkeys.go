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
	// like Helix, the result shows while the regex is typed; Esc puts the
	// selection back
	base := a.sel
	a.promptBase = &base
	a.onPromptLive = func(line string) {
		a.sel = base
		if line == "" {
			return
		}
		if re, err := selection.Compile(line); err == nil {
			shown := a.msg
			run(re)
			a.msg = shown
		}
	}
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
	a.prompt, a.onPrompt, a.onPromptLive, a.promptBase = "", nil, nil, nil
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

// cancelPrompt closes a prompt without running it: a selection prompt
// gives the selection back as it was before the preview.
func (a *App) cancelPrompt() {
	if a.promptBase != nil {
		a.sel = *a.promptBase
	}
	a.closePrompt()
}

// promptTyped shows the preview of what the prompt holds, if it has one.
func (a *App) promptTyped() {
	if a.onPromptLive != nil {
		a.onPromptLive(a.cmdline)
	}
}
