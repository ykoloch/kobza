package main

import (
	"bytes"
	"time"

	"github.com/ykoloch/kobza/internal/format"
	"github.com/ykoloch/kobza/internal/lang"
	"github.com/ykoloch/kobza/internal/text"
)

// formatWait is how long writing waits for a language server to format.
const formatWait = 2 * time.Second

// formatBuffer formats the current buffer, as Helix does: with the
// formatter the config names for the language, else the language server,
// else an installed formatter of the language's own. It reports whether
// the text changed; one undo step brings the old text back. A language
// nothing formats is not an error.
func (a *App) formatBuffer() (changed bool, err error) {
	name := lang.Detect(a.path).Name
	before := a.buf.Version()

	if argv, ok := a.cfg.Formatter(name); ok {
		err = a.formatWith(argv)
		return a.buf.Version() != before, err
	}
	if cl := a.lsp.client; cl != nil && a.lsp.buf == a.buf && cl.CanFormat() {
		a.syncLSP()
		unit, width := lang.Indent(name)
		spaces := unit != "\t"
		if spaces {
			width = len(unit)
		}
		edits, ferr := cl.Format(a.path, width, spaces, formatWait)
		if ferr == nil {
			if len(edits) > 0 {
				a.checkpoint()
				a.applySpans(resolveEdits(a.buf.Bytes(), edits, cl.Encoding()))
			}
			return a.buf.Version() != before, nil
		}
		// the server couldn't: an installed formatter may
		if argv, ok := format.Builtin(name); ok {
			if e := a.formatWith(argv); e != nil {
				return false, e
			}
			return a.buf.Version() != before, nil
		}
		return false, ferr
	}
	if argv, ok := format.Builtin(name); ok {
		err = a.formatWith(argv)
		return a.buf.Version() != before, err
	}
	return false, nil
}

// formatWith pipes the buffer through a formatter and puts what comes
// back in its place.
func (a *App) formatWith(argv []string) error {
	out, err := format.Run(argv, a.path, a.buf.Bytes())
	if err != nil {
		return err
	}
	a.setContent(out)
	return nil
}

// setContent replaces the buffer's text with next as one undo step,
// changing only the stretch that differs; cursors keep their place in the
// text around it.
func (a *App) setContent(next []byte) {
	old := a.buf.Bytes()
	if bytes.Equal(old, next) {
		return
	}
	start := 0
	for start < min(len(old), len(next)) && old[start] == next[start] {
		start++
	}
	tail := 0
	for tail < min(len(old), len(next))-start && old[len(old)-1-tail] == next[len(next)-1-tail] {
		tail++
	}
	a.checkpoint()
	a.buf.Delete(start, len(old)-tail)
	a.buf.Insert(start, next[start:len(next)-tail])

	delta := len(next) - len(old)
	moved := func(off int) int {
		switch {
		case off <= start:
			return off
		case off >= len(old)-tail:
			return off + delta
		}
		return start
	}
	a.sel = a.sel.Transform(func(r text.Range) text.Range {
		return text.Range{Anchor: a.clampToRune(moved(r.Anchor)), Head: a.clampToRune(moved(r.Head))}
	})
}

// format is :format, Helix's too: format the buffer and say what happened.
func (a *App) format() {
	if a.path == "" {
		a.msg = message{text: "nothing to format: no file name", err: true}
		return
	}
	changed, err := a.formatBuffer()
	switch {
	case err != nil:
		a.msg = message{text: "format failed: " + err.Error(), err: true}
	case changed:
		a.msg = message{text: "formatted"}
	default:
		a.msg = message{text: "already formatted"}
	}
}
