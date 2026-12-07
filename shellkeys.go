package main

import (
	"strings"

	"github.com/ykoloch/kobza/internal/edit"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/shell"
	"github.com/ykoloch/kobza/internal/text"
)

// openTextPrompt reads a line under label and hands it to run on Enter.
func (a *App) openTextPrompt(label string, run func(string)) {
	a.mode = mode.Command
	a.prompt.label = label
	a.prompt.onEnter = run
}

// selectedText is what each selection holds, a bare cursor its rune.
func (a *App) selectedText() []string {
	var out []string
	for _, r := range a.sel.Ranges() {
		w := r.MinWidth1(a.buf)
		out = append(out, string(a.buf.Slice(w.From(), w.To())))
	}
	return out
}

// pipe runs line once per selection with its text on stdin; the first
// failure stops it, says what the command said, and changes nothing.
func (a *App) pipe(line string) ([]string, bool) {
	var outs []string
	for _, in := range a.selectedText() {
		out, err := shell.Run(line, []byte(in))
		if err != nil {
			a.msg = message{text: err.Error(), err: true}
			return nil, false
		}
		outs = append(outs, string(out))
	}
	return outs, true
}

// shellPipe (Helix's |) replaces each selection with the output of the
// command that was fed that selection.
func (a *App) shellPipe() {
	a.openTextPrompt("pipe:", func(line string) {
		outs, ok := a.pipe(line)
		if !ok {
			return
		}
		a.checkpoint()
		a.editRangesAt(func(buf *text.Buffer, r text.Range, i int) text.Range {
			return edit.Overwrite(buf, r, outs[i])
		})
		a.leaveSelect()
	})
}

// shellPipeTo (A-|) runs the command on each selection and drops the
// output: for commands with an effect of their own, like a clipboard.
func (a *App) shellPipeTo() {
	a.openTextPrompt("pipe-to:", func(line string) {
		if _, ok := a.pipe(line); ok {
			a.msg = message{text: "done"}
		}
	})
}

// shellInsert (!) and shellAppend (A-!) run the command with no input and
// put its output before or after each selection; the output's last line
// break is dropped, so `date` goes inline.
func (a *App) shellInsert(after bool) {
	label := "insert-output:"
	if after {
		label = "append-output:"
	}
	a.openTextPrompt(label, func(line string) { a.insertOutput(line, after) })
}

// insertOutput runs a shell command and puts its output before every
// selection, or after it; it is ! and A-! and :insert-output.
func (a *App) insertOutput(command string, after bool) {
	out, err := shell.Run(command, nil)
	if err != nil {
		a.msg = message{text: err.Error(), err: true}
		return
	}
	s := strings.TrimSuffix(string(out), "\n")
	a.checkpoint()
	a.editRanges(func(buf *text.Buffer, r text.Range) text.Range {
		w := r.MinWidth1(buf)
		pos := w.From()
		if after {
			pos = w.To()
		}
		buf.Insert(pos, []byte(s))
		return text.Range{Anchor: pos, Head: pos + len(s)}
	})
	a.leaveSelect()
}

// shellKeep ($) keeps the selections for which the command succeeds.
func (a *App) shellKeep() {
	a.openTextPrompt("keep-pipe:", func(line string) {
		var keep []text.Range
		primary := 0
		for i, r := range a.sel.Ranges() {
			in := a.selectedText()[i]
			if _, err := shell.Run(line, []byte(in)); err == nil {
				if i <= a.sel.PrimaryIndex() {
					primary = len(keep)
				}
				keep = append(keep, r)
			}
		}
		if len(keep) == 0 {
			a.msg = message{text: "nothing selected", err: true}
			return
		}
		a.sel = text.NewSelection(keep, primary)
	})
}
