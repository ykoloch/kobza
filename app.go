package main

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"time"
	"unicode/utf8"

	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/config"
	"github.com/ykoloch/kobza/internal/edit"
	"github.com/ykoloch/kobza/internal/highlight"
	"github.com/ykoloch/kobza/internal/history"
	"github.com/ykoloch/kobza/internal/lang"
	"github.com/ykoloch/kobza/internal/lsp"
	"github.com/ykoloch/kobza/internal/markdown"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/motion"
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/register"
	"github.com/ykoloch/kobza/internal/render"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/theme"
	"github.com/ykoloch/kobza/internal/tree"
	"github.com/ykoloch/kobza/internal/vcs"
	"github.com/ykoloch/kobza/internal/view"
)

type App struct {
	scr       tcell.Screen
	buf       *text.Buffer
	theme     *theme.Theme
	sel       text.Selection
	hist      history.History
	regs      register.Registers
	lsp       lspState
	cfg       config.Config
	cfgErr    error
	themeName string
	hooks     pickerHooks
	wins      windowSet
	// the ':' line's completion popup, and the theme to bring back if a
	// previewed one isn't chosen
	comp        *completion
	themeBackup *savedTheme
	// the language server's completion popup in insert mode
	lc *lspCompletion
	// folded lines of the current buffer
	folds view.Folds
	// the last f, t, F or T, for A-.; the pair mr replaces; whether the
	// command in hand was given a count
	lastFind     lastFind
	jumps        jumpList
	jumpWatched  map[*text.Buffer]bool
	projectRoot  string // a folder given on the command line
	inlays       map[*text.Buffer]*inlayState
	occ          occurrenceState
	sig          *lsp.Signature
	snip         *snippetState
	snipWatched  map[*text.Buffer]bool
	objStack     []objSel // what A-o grew the selection from
	surOld       rune
	counted      bool
	autoSave     *time.Timer
	autoSaveSeen int
	// the documentation popup, closed by the next key
	hoverLines []markdown.Line
	hoverTop   int
	// the last search, for n and N
	searchRe *regexp.Regexp
	// every open buffer; cur is the live one (see doc), prev the one before
	docs      []*doc
	cur, prev int
	syn       syntaxCache
	git       gitCache // how the buffer differs from the last commit
	// the current Insert session already has its undo point
	insertSaved bool
	practice    bool // see doc
	top         int
	topSub      int // the row of the top line the screen starts at, when it is wrapped
	count       int // zero means "not typed in"
	path        string
	saved       int // the buffer's Version as of the last load or write
	mode        mode.Mode
	objCount    int    // the count typed before m, kept until the object's char
	pending     rune   // a prefix key waiting for its second key, like 'g'; 0 if none
	height      int    // text rows on screen as of the last frame
	cmdline     string // typed after ':', the colon not included
	prompt      promptState
	msg         message        // the footer's bottom row until the next key
	picker      *picker.Picker // open over the text; nil when closed

	// the file tree, kept while hidden so its open folders survive
	tree      *tree.Tree
	treeShown bool
	treeFocus bool // keys go to the tree, not the text
}

// pickerHooks is what the open picker does besides listing: Enter, a
// moving selection, a changed query, Esc.
type pickerHooks struct {
	// what Enter does in a picker that is not the file picker: it gets the
	// chosen line, and says whether the editor should quit
	onPick func(line string) (quit bool)
	// the theme picker shows a theme as you go; onCancel puts it back
	onMove   func(item string)
	onCancel func()
	onQuery  func(query string) // a dynamic picker's query changed
}

// promptState is a prompt other than ':', like Helix's select: it labels
// the line and takes the typed text in place of a command.
type promptState struct {
	label   string
	onEnter func(line string)
	onLive  func(line string) // a selection prompt previews as it is typed
	base    *text.Selection   // the selection to give back on Esc
}

// syntaxCache is the syntax scopes of the buffer, for the version of it
// and the language they were made for.
type syntaxCache struct {
	spans   highlight.Spans
	buf     *text.Buffer
	ver     int
	lang    string
	session *highlight.Session // the syntax tree of buf, reused between edits
}

// message is a line for the footer's bottom row: a result or an error.
type message struct {
	text string
	err  bool
}

func (a *App) Init() {
	var err error
	a.scr, err = tcell.NewScreen()
	if err != nil {
		log.Fatal(err)
	}

	if err = a.scr.Init(); err != nil {
		log.Fatal(err)
	}

	a.scr.EnableFocus()
	view.ScrollOff = a.cfg.Editor.Scrolloff
	if err = a.setTheme(a.cfg.Theme); err != nil {
		a.cfgErr = err
		if err = a.setTheme(config.DefaultTheme); err != nil {
			log.Fatal(err)
		}
	}
	if a.cfgErr != nil {
		a.msg = message{text: a.cfgErr.Error(), err: true}
	}
}

// setTheme switches to a bundled theme by name.
func (a *App) setTheme(name string) error {
	th, err := theme.Load(name)
	if err != nil {
		return err
	}
	if !a.cfg.Editor.Undercurl {
		th.Straight()
	}
	a.theme, a.themeName = th, name
	return nil
}

func (a *App) Run() {
	for {
		a.height = render.TextHeight(a.scr)
		if len(a.docs) > 1 {
			a.height-- // the bufferline
		}
		treeHeight := a.height
		if a.windowCount() > 1 {
			// the window's own rows, its statusline apart
			a.height = max(a.windowRects()[a.wins.active].H-1, 0)
		}
		a.syncFolds()
		cursorLine, _ := a.buf.LineOf(a.sel.Primary().Cursor(a.buf))
		// the cursor never sits in a fold: it opens
		for a.folds.Hidden(cursorLine) {
			a.folds.Remove(cursorLine)
		}
		a.follow()
		a.refreshHighlight()
		a.git.refresh(a.buf, a.path)
		a.syncLSP()
		a.refreshHints()
		a.refreshOccurrences()
		a.refreshSymbols()
		// read every frame: a checkout in another pane shows on the next key
		st := render.Status{
			Path:     a.path,
			Branch:   vcs.Branch(filepath.Dir(a.path)),
			Lang:     lang.Detect(a.path),
			Modified: a.modified(),
			Spans:    a.syn.spans,
			Signs:    a.signs(),
			Git:      a.git.marks,
			Tabs:     a.tabs(),
			Diags:    a.diagSpans(),

			Cmdline: a.cmdline,
			Prompt:  a.prompt.label,
			Message: a.msg.text,
			Pending: a.pendingKeys(),

			Relative: a.cfg.Editor.RelativeLineNumbers(),
			IsError:  a.msg.err,
			Picker:   a.picker,
		}
		if a.mode == mode.Normal {
			st.Scope = a.breadcrumb()
		}
		st.Hover, st.HoverTop = a.hoverLines, a.hoverTop
		st.Complete = a.completionView()
		st.Menu = a.lcView()
		switch a.pending {
		case ' ':
			st.Info = a.spaceMenu()
		case pendingWindow:
			st.Info = a.windowMenu()
		}
		if a.windowCount() > 1 {
			st.Windows = a.windowsView()
		}
		if a.treeShown {
			a.tree.Scroll(treeHeight)
			st.Tree, st.TreeFocus, st.TreeWidth = a.tree, a.treeFocus, a.cfg.Editor.FileTree.Width
		}
		st.Folds = &a.folds
		st.Wrap, st.TopSub = a.wrapOptions(), a.topSub
		st.Hints = a.hintsView()
		st.Signature = a.signatureView()
		st.Occurrences = a.occ.spans
		render.Draw(a.scr, a.buf, a.top, a.sel, a.mode, a.theme, st)
		a.scr.Show()

		ev := a.scr.PollEvent()
		switch ev := ev.(type) {
		case *tcell.EventKey:
			if a.handleKey(ev) {
				return
			}
		case *tcell.EventInterrupt:
			// a language server's answer, to run here
			if f, ok := ev.Data().(func()); ok {
				f()
			}
		case *tcell.EventFocus:
			if !ev.Focused && a.cfg.Editor.AutoSave().FocusLost {
				a.saveQuietly()
			}
		case *tcell.EventResize:
			// N.B. - expensive, according to tcell docs
			a.scr.Sync()
		case nil:
			return
		}
		a.scheduleAutoSave()
	}
}

// modified reports unsaved changes: the buffer moved past the last save.
func (a *App) modified() bool {
	return !a.practice && a.buf.Version() != a.saved
}

// open shows the file at path in a buffer of its own, a new file if it
// doesn't exist; a file that is already open is switched to.
func (a *App) open(path string) {
	if i := a.docIndex(path); i >= 0 {
		a.switchTo(i)
		return
	}
	content, err := readFile(path)
	if err != nil {
		a.msg = message{text: err.Error(), err: true}
		return
	}
	b := text.New(content)
	a.addDoc(&doc{buf: b, path: path, saved: b.Version(), sel: text.Single(text.Range{})})
	a.restoreFolds()
}

// readFile reads path; a missing file is an empty new one, not an error.
func readFile(path string) ([]byte, error) {
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return content, err
}

// checkpoint records the state before an edit as one undo step.
func (a *App) checkpoint() {
	a.hist.Save(a.buf.Snapshot(), a.sel)
}

// checkpointInsert makes a whole Insert session one undo step: it saves
// before the session's first edit and is a no-op after that, so entering
// insert and leaving it untouched leaves no empty step.
func (a *App) checkpointInsert() {
	if a.insertSaved {
		return
	}
	a.checkpoint()
	a.insertSaved = true
}

func (a *App) undo() {
	if snap, sel, ok := a.hist.Undo(a.buf.Snapshot(), a.sel); ok {
		a.buf.Restore(snap)
		a.sel = sel
	}
}

func (a *App) redo() {
	if snap, sel, ok := a.hist.Redo(a.buf.Snapshot(), a.sel); ok {
		a.buf.Restore(snap)
		a.sel = sel
	}
}

// replace swaps the selection's runes for with as one undo step; with
// nothing under the cursor it leaves no step.
func (a *App) replace(with string) {
	if !a.anythingToEdit() {
		return
	}
	a.checkpoint()
	a.editRanges(func(buf *text.Buffer, r text.Range) text.Range { return edit.Replace(buf, r, with) })
	a.leaveSelect()
}

// reload swaps the buffer's content for the file on disk, like Helix's
// :reload: unsaved changes go without asking. It is an edit, so u brings
// them back, and the result counts as saved. No path: nothing to do.
func (a *App) reload() {
	if a.path == "" {
		return
	}
	content, err := os.ReadFile(a.path)
	if err != nil {
		a.msg = message{text: fmt.Sprintf("can't reload %s: %v", a.path, err), err: true}
		return
	}
	if !bytes.Equal(a.buf.Bytes(), content) {
		a.checkpoint()
		a.buf.Delete(0, a.buf.Len())
		a.buf.Insert(0, content)
	}
	a.saved = a.buf.Version()
	a.sel = a.sel.Transform(func(r text.Range) text.Range {
		return text.Range{Anchor: a.clampToRune(r.Anchor), Head: a.clampToRune(r.Head)}
	})
}

// clampToRune pulls off back inside the buffer and onto the start of a
// rune: after a reload the old offset may be past the end or mid-rune.
func (a *App) clampToRune(off int) int { return clampOffset(a.buf, off) }

func clampOffset(buf *text.Buffer, off int) int {
	off = min(max(off, 0), buf.Len())
	for off > 0 && off < buf.Len() && !utf8.RuneStart(buf.Slice(off, off+1)[0]) {
		off--
	}
	return off
}

// step, span and jump are the motion keys: in Select mode each extends
// the selection from its anchor, in Normal it moves or makes an object.
func (a *App) step(m motion.Motion, n int) text.Selection {
	return a.sel.Transform(func(r text.Range) text.Range {
		if a.mode == mode.Select {
			return motion.Extend(m, a.buf, r, n)
		}
		return motion.Repeat(m, a.buf, r, n)
	})
}

func (a *App) span(m motion.Motion, n int) text.Selection {
	return a.sel.Transform(func(r text.Range) text.Range {
		if a.mode == mode.Select {
			return motion.Extend(m, a.buf, r, n)
		}
		return motion.Span(m, a.buf, r, n)
	})
}

func (a *App) jump(m motion.Motion) text.Selection {
	return a.sel.Transform(func(r text.Range) text.Range {
		if a.mode == mode.Select {
			return motion.Extend(m, a.buf, r, 1)
		}
		return m(a.buf, r)
	})
}

// toggleSelect is v: into Select mode and back to Normal. Entering at the
// very end of the buffer steps the anchor back one rune, so there is
// something to select there, like Helix.
func (a *App) toggleSelect() {
	if a.mode == mode.Select {
		a.mode = mode.Normal
		return
	}
	a.mode = mode.Select
	a.sel = a.sel.Transform(func(r text.Range) text.Range {
		if r.Anchor == r.Head && r.Head == a.buf.Len() && a.buf.Len() > 0 {
			for start := range a.buf.RunesBack(r.Anchor) {
				r.Anchor = start
				break
			}
		}
		return r
	})
}

// leaveSelect returns to Normal after a verb acted on the selection.
func (a *App) leaveSelect() {
	if a.mode == mode.Select {
		a.mode = mode.Normal
	}
}

// editRanges applies a verb to every range, first to last. An edit moves
// everything after it, so each range is shifted by what the earlier ones
// added or cut before the verb sees it; the verbs themselves know nothing
// about the other ranges.
func (a *App) editRanges(verb func(*text.Buffer, text.Range) text.Range) {
	a.editRangesAt(func(buf *text.Buffer, r text.Range, _ int) text.Range { return verb(buf, r) })
}

// editRangesAt is editRanges for verbs that need the range's number, like
// paste: the i-th range gets the i-th yanked text.
func (a *App) editRangesAt(verb func(buf *text.Buffer, r text.Range, i int) text.Range) {
	in := a.sel.Ranges()
	out := make([]text.Range, len(in))
	shift := 0
	for i, r := range in {
		r.Anchor += shift
		r.Head += shift
		before := a.buf.Len()
		out[i] = verb(a.buf, r, i)
		shift += a.buf.Len() - before
	}
	a.sel = text.NewSelection(out, a.sel.PrimaryIndex())
}

// insertAtCursors types s at every cursor.
func (a *App) insertAtCursors(s string) {
	a.editRanges(func(buf *text.Buffer, r text.Range) text.Range { return edit.Insert(buf, r, s) })
}

// anythingToEdit reports whether any range has a rune to act on: none
// has one only with every cursor at the end of the buffer.
func (a *App) anythingToEdit() bool {
	for _, r := range a.sel.Ranges() {
		if w := r.MinWidth1(a.buf); w.From() != w.To() {
			return true
		}
	}
	return false
}

// refreshHighlight reparses the buffer when it, or the file's language,
// changed since the spans were made. The tree is reparsed after an edit;
// the scopes are named lazily, as the renderer asks for them.
func (a *App) refreshHighlight() { a.syn.refresh(a.buf, a.path) }

// refresh makes the cache hold the scopes of buf at its present version,
// parsing again if the text or the file's language changed.
func (c *syntaxCache) refresh(buf *text.Buffer, path string) {
	name := lang.Detect(path).Name
	if c.buf == buf && c.ver == buf.Version() && c.lang == name {
		return
	}
	// another file or language, or too big for a tree: the old one is of no use
	tooBig := buf.Len() > highlight.MaxSize
	if c.buf != buf || c.lang != name || tooBig {
		if c.session != nil {
			c.session.Close()
			c.session = nil
		}
	}
	// also after the text shrank back under the limit
	if c.session == nil && !tooBig {
		if h, ok := highlight.Cached(name); ok {
			c.session = h.Session()
		}
	}
	c.buf, c.ver, c.lang = buf, buf.Version(), name
	c.spans = highlight.Spans{}
	if c.session != nil {
		c.spans = c.session.Highlight(buf.Bytes())
	}
}

// scheduleAutoSave (re)starts the quiet-time timer when the text changed:
// after the configured delay without edits, every changed buffer with a
// name is written.
func (a *App) scheduleAutoSave() {
	delay := a.cfg.Editor.AutoSave().DelayMs
	if delay == 0 || !a.modified() || a.autoSaveSeen == a.buf.Version() {
		return
	}
	a.autoSaveSeen = a.buf.Version()
	if a.autoSave != nil {
		a.autoSave.Stop()
	}
	a.autoSave = time.AfterFunc(time.Duration(delay)*time.Millisecond, func() { a.post(a.saveQuietly) })
}

// saveQuietly writes the changed buffers that have a name, saying nothing
// and leaving the rest alone.
func (a *App) saveQuietly() {
	if a.mode == mode.Insert {
		return // not while a word is half typed
	}
	keep := a.msg
	a.forEachDoc(func() {
		if a.modified() && a.path != "" {
			a.write(nil)
		}
	})
	a.msg = keep
}

// indent shifts the selected lines by n indentation levels, the language's
// own unit, and keeps the selection on its text.
func (a *App) indent(in bool, n int) {
	unit, width := lang.Indent(lang.Detect(a.path).Name)
	a.checkpoint()
	if in {
		a.sel = edit.Indent(a.buf, a.sel, unit, n)
	} else {
		a.sel = edit.Unindent(a.buf, a.sel, unit, width, n)
	}
	a.leaveSelect()
}

// toggleComment comments or uncomments the selected lines with the
// language's line comment; for a language that has only block comments,
// it wraps the selections instead.
func (a *App) toggleComment() {
	line, open, close := lang.Comment(lang.Detect(a.path).Name)
	a.checkpoint()
	if line == "" {
		a.sel = edit.ToggleBlockComment(a.buf, a.sel, open, close)
	} else {
		a.sel = edit.ToggleComment(a.buf, a.sel, line)
	}
	a.leaveSelect()
}

// toggleBlockComment wraps the selections in the language's block comment.
func (a *App) toggleBlockComment() {
	_, open, close := lang.Comment(lang.Detect(a.path).Name)
	if open == "" {
		a.msg = message{text: "no block comment for this language", err: true}
		return
	}
	a.checkpoint()
	a.sel = edit.ToggleBlockComment(a.buf, a.sel, open, close)
	a.leaveSelect()
}

// vertical is the motion for j and k: a line down or up on the screen,
// folded lines counting as one.
func (a *App) vertical(dir int) motion.Motion {
	return func(buf *text.Buffer, r text.Range) text.Range {
		// a wrapped line is several rows: j goes to the next of them
		if l := a.layout(); l.Wrap.Active() {
			l.Buf = buf
			return motion.Visual(l, r, dir)
		}
		line, _ := buf.LineOf(r.Cursor(buf))
		target := a.folds.Prev(line)
		if dir > 0 {
			target = a.folds.Next(line)
		}
		return motion.VerticalTo(buf, r, target)
	}
}
