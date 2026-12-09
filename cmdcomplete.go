package main

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/render"
	"github.com/ykoloch/kobza/internal/theme"
)

// argKind is what a typed command takes after its name, for completion.
type argKind int

const (
	argNone argKind = iota
	argFile
	argTheme
	argBuffer
)

// typedCmd is a ':' command as completion lists it. Every name and alias
// is accepted by runCommand.
type typedCmd struct {
	name    string
	aliases []string
	doc     string
	arg     argKind
}

var typedCmds = []typedCmd{
	{"quit", []string{"q"}, "Close the window, or the editor from the last one", argNone},
	{"quit!", []string{"q!"}, "Close the window, dropping unsaved changes", argNone},
	{"vsplit", []string{"vs"}, "Split the window, the new one to the right", argFile},
	{"hsplit", []string{"hs", "sp", "split"}, "Split the window, the new one below", argFile},
	{"only", []string{"on"}, "Close every window but this one", argNone},
	{"tutor", nil, "Open the tutorial", argNone},
	{"config-open", []string{"config", "cfg"}, "Open the config file", argNone},
	{"config-reload", []string{"cfgr"}, "Read the config file again and apply it", argNone},
	{"set", []string{"set-option"}, "Change an option: :set line-number relative", argNone},
	{"toggle-soft-wrap", []string{"wrap"}, "Draw long lines on several rows, or on one", argNone},
	{"quit-all", []string{"qa"}, "Close the editor", argNone},
	{"quit-all!", []string{"qa!"}, "Close the editor, dropping unsaved changes", argNone},
	{"open", []string{"o", "e", "edit"}, "Open a file", argFile},
	{"write", []string{"w"}, "Write the buffer to its file, or to a path", argFile},
	{"write!", []string{"w!"}, "Write over a file changed on disk since it was read", argFile},
	{"write-quit", []string{"wq", "x"}, "Write the buffer and close the window", argFile},
	{"write-all", []string{"wa"}, "Write every changed buffer", argNone},
	{"write-quit-all", []string{"wqa", "xa"}, "Write every changed buffer and close the editor", argNone},
	{"insert-output", nil, "Insert a shell command's output before the selections", argNone},
	{"append-output", nil, "Append a shell command's output after the selections", argNone},
	{"format", []string{"fmt"}, "Format the buffer", argNone},
	{"reload", []string{"rl"}, "Reload the buffer from disk", argNone},
	{"reload-all", []string{"rla"}, "Reload every buffer from disk", argNone},
	{"theme", nil, "Change the theme", argTheme},
	{"buffer", []string{"b"}, "Go to a buffer by number or part of its path", argBuffer},
	{"buffer-next", []string{"bn", "bnext"}, "Go to the next buffer", argNone},
	{"buffer-previous", []string{"bp", "bprev"}, "Go to the previous buffer", argNone},
	{"buffer-close", []string{"bc", "bclose"}, "Close the buffer", argNone},
	{"buffer-close!", []string{"bc!", "bclose!"}, "Close the buffer, dropping unsaved changes", argNone},
}

// compItem is a candidate of the completion popup.
type compItem struct{ text, doc string }

// completion is the popup under way: what the line starts with, the
// candidates for the word being typed, and the one Tab is on (-1: none).
type completion struct {
	base  string
	items []compItem
	idx   int
}

// compute lists the candidates for the word at the end of the command line.
func (a *App) compute() completion {
	line := a.cmdline
	i := strings.LastIndexByte(line, ' ')
	if i < 0 {
		return completion{items: rank(line, commandItems()), idx: -1}
	}
	base, partial := line[:i+1], line[i+1:]
	name, _, _ := strings.Cut(line, " ")
	var kind argKind
	for _, c := range typedCmds {
		if c.name == name || slices.Contains(c.aliases, name) {
			kind = c.arg
		}
	}
	var items []compItem
	switch kind {
	case argTheme:
		for _, n := range theme.Names() {
			items = append(items, compItem{text: n})
		}
		items = rank(partial, items)
	case argBuffer:
		a.stash()
		for _, d := range a.docs {
			if d.path != "" {
				items = append(items, compItem{text: d.path})
			}
		}
		items = rank(partial, items)
	case argFile:
		items = pathItems(partial)
	}
	return completion{base: base, items: items, idx: -1}
}

func commandItems() []compItem {
	items := make([]compItem, 0, len(typedCmds))
	for _, c := range typedCmds {
		doc := c.doc
		if len(c.aliases) > 0 {
			doc = "(" + strings.Join(c.aliases, ", ") + ") " + doc
		}
		items = append(items, compItem{text: c.name, doc: doc})
	}
	return items
}

// rank keeps the items that fuzzy-match partial, best first; all of them,
// in order, for an empty one. Aliases count too, through the doc.
func rank(partial string, items []compItem) []compItem {
	if partial == "" {
		return items
	}
	type scored struct {
		item  compItem
		score int
	}
	var out []scored
	for _, it := range items {
		score, _, ok := picker.Match(partial, it.text)
		// an alias typed in full comes first: "rla" is reload-all, not reload
		if aliases, found := strings.CutPrefix(it.doc, "("); found {
			list, _, _ := strings.Cut(aliases, ")")
			for _, al := range strings.Split(list, ", ") {
				if al == partial {
					score, ok = 1<<20, true
				}
			}
		}
		if ok {
			out = append(out, scored{it, score})
		}
	}
	slices.SortStableFunc(out, func(x, y scored) int {
		return cmp.Or(cmp.Compare(y.score, x.score), cmp.Compare(len(x.item.text), len(y.item.text)))
	})
	items = items[:0:0]
	for _, s := range out {
		items = append(items, s.item)
	}
	return items
}

// pathItems lists what can follow a typed path: the entries of its folder
// that start with what is typed of the name; folders end with a slash.
func pathItems(partial string) []compItem {
	dir, name := filepath.Split(partial)
	read := dir
	if read == "" {
		read = "."
	}
	entries, err := os.ReadDir(read)
	if err != nil {
		return nil
	}
	var items []compItem
	for _, e := range entries {
		n := e.Name()
		if strings.HasPrefix(n, ".") && !strings.HasPrefix(name, ".") {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(n), strings.ToLower(name)) {
			continue
		}
		if e.IsDir() {
			n += "/"
		}
		items = append(items, compItem{text: dir + n})
	}
	return items
}

// complete steps through the candidates with Tab: the first Tab lists
// them from what is typed, each one fills the line in place of the word.
// A theme is shown as it is chosen.
func (a *App) complete(by int) {
	if a.comp == nil {
		c := a.compute()
		a.comp = &c
	}
	n := len(a.comp.items)
	if n == 0 {
		return
	}
	a.comp.idx = ((a.comp.idx+by)%n + n) % n
	a.cmdline = a.comp.base + a.comp.items[a.comp.idx].text
	if name, _, _ := strings.Cut(a.cmdline, " "); name == "theme" {
		if a.themeBackup == nil {
			a.themeBackup = &savedTheme{a.theme, a.themeName}
		}
		_ = a.setTheme(a.comp.items[a.comp.idx].text)
	}
}

// savedTheme is the theme to bring back when a previewed one isn't chosen.
type savedTheme struct {
	th   *theme.Theme
	name string
}

// dropCompletion ends the popup; restore also undoes a theme preview.
func (a *App) dropCompletion(restore bool) {
	if restore && a.themeBackup != nil {
		a.theme, a.themeName = a.themeBackup.th, a.themeBackup.name
	}
	a.themeBackup, a.comp = nil, nil
}

// completionView is what the footer shows above the statusline.
func (a *App) completionView() *render.Complete {
	if a.mode != mode.Command || a.prompt.label != "" {
		return nil
	}
	c := a.comp
	if c == nil {
		fresh := a.compute()
		c = &fresh
	}
	if len(c.items) == 0 {
		return nil
	}
	v := &render.Complete{Index: c.idx}
	for _, it := range c.items {
		v.Items = append(v.Items, render.CompleteItem{Text: it.text, Doc: it.doc})
	}
	return v
}

// commandLineKey handles the keys of ':' that are about completion;
// false leaves the key to the usual typing.
func (a *App) commandLineKey(ev *tcell.EventKey) bool {
	if a.prompt.label != "" {
		return false
	}
	switch ev.Key() {
	case tcell.KeyTab, tcell.KeyDown, tcell.KeyCtrlN:
		a.complete(1)
	case tcell.KeyBacktab, tcell.KeyUp, tcell.KeyCtrlP:
		a.complete(-1)
	default:
		return false
	}
	return true
}
