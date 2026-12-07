package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/search"
	"github.com/ykoloch/kobza/internal/text"
)

// openSearch reads a regex and goes to its first match from the cursor.
func (a *App) openSearch(forward bool) {
	label := "search:"
	if !forward {
		label = "rsearch:"
	}
	// the prompt takes the mode over; Select comes back for the jump
	was := a.mode
	a.openPromptWith(label, search.Compile, func(re *regexp.Regexp) {
		if was == mode.Select {
			a.mode = mode.Select
		}
		a.searchRe = re
		a.searchNext(forward)
	})
}

// searchNext selects the next match of the last search, wrapping round;
// in Select mode it extends the selection to the match instead.
func (a *App) searchNext(forward bool) {
	if a.searchRe == nil {
		a.msg = message{text: "no search yet: / starts one", err: true}
		return
	}
	cur := a.sel.Primary()
	var from int
	switch {
	case forward && cur.Anchor == cur.Head:
		_, size := a.buf.RuneAt(cur.Cursor(a.buf))
		from = cur.Cursor(a.buf) + max(size, 1)
	case forward:
		from = cur.To()
	default:
		from = cur.From()
	}
	start, end, ok := search.Find(a.buf.Bytes(), a.searchRe, from, forward)
	if !ok {
		a.msg = message{text: "no matches: " + a.searchRe.String(), err: true}
		return
	}
	next := text.Range{Anchor: start, Head: end}
	if a.mode == mode.Select {
		next.Anchor = cur.Anchor
	}
	a.sel = a.sel.WithPrimary(next)
}

// searchSelection makes the selection the search pattern, as plain text,
// whole words only if it is one word; n and N then go through it.
func (a *App) searchSelection() {
	cur := a.sel.Primary()
	if cur.Anchor == cur.Head {
		cur = cur.MinWidth1(a.buf)
	}
	word := strings.TrimSpace(string(a.buf.Slice(cur.From(), min(cur.To(), a.buf.Len()))))
	if word == "" {
		return
	}
	pattern := regexp.QuoteMeta(word)
	if isWord(word) {
		pattern = `\b` + pattern + `\b`
	}
	re, err := search.Compile(pattern)
	if err != nil {
		return
	}
	a.searchRe = re
	a.msg = message{text: "search: " + word}
}

func isWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 127) {
			return false
		}
	}
	return true
}

// globalSearch reads a regex and lists its matches in the project's
// files; Enter opens the file at the match.
func (a *App) globalSearch() {
	a.openPromptWith("global search:", search.Compile, func(re *regexp.Regexp) {
		root := picker.Workspace(".")
		hits := search.Project(root, picker.Files(root, picker.MaxFiles), re)
		if len(hits) == 0 {
			a.msg = message{text: "no matches: " + re.String(), err: true}
			return
		}
		byItem := map[string]search.Hit{}
		items := make([]string, len(hits))
		for i, h := range hits {
			items[i] = fmt.Sprintf("%s:%d:%d  %s", h.Path, h.Line+1, h.Col+1, strings.TrimSpace(h.Text))
			byItem[items[i]] = h
		}
		a.searchRe = re
		a.picker = picker.NewList(items)
		a.onPick = func(item string) bool {
			h := byItem[item]
			a.open(cwdRelative(filepath.Join(root, h.Path)))
			if a.msg.err {
				return false
			}
			off := min(a.buf.Offset(h.Line, 0)+h.Col, a.buf.Len())
			off = a.clampToRune(off)
			a.sel = text.Single(text.Range{Anchor: off, Head: off})
			return false
		}
	})
}
