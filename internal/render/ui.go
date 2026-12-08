package render

import (
	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/theme"
	"github.com/ykoloch/kobza/internal/vcs"
)

// ui holds what Draw paints with, resolved from the theme once per frame.
// Text-area entries are layers, patched per cell; gutter ones are final.
type ui struct {
	th           *theme.Theme
	scopes       map[string]theme.Style // th.Get by scope, for this frame
	base         theme.Style            // background + text
	cursorline   theme.Style            // base + the cursor line's band
	selection    theme.Style            // layer over the line
	occurrence   theme.Style            // layer over the other places of the symbol under the cursor
	cursor       theme.Style            // layer over everything, in normal mode
	cursorInsert theme.Style            // the same layer in insert mode
	cursorSelect theme.Style            // and in select mode
	// the other ranges of a multiple selection: not the primary one
	selection2    theme.Style
	cursor2       theme.Style
	cursor2Insert theme.Style
	cursor2Select theme.Style
	linenr        tcell.Style
	linenrSel     tcell.Style // the cursor line's gutter
	statusline    tcell.Style
	// the bar of a window the cursor is not in
	statuslineInactive tcell.Style
	modeNormal         tcell.Style // the mode chip, over statusline
	// the whole bar, chip included, in insert mode
	statuslineInsert tcell.Style
	// the git branch chip: the cursor line's band over the bar
	branch tcell.Style
	errMsg tcell.Style // an error in the footer's bottom row

	popupInfo  tcell.Style // the hint box after space, border included
	textInfo   tcell.Style // its rows
	separator  tcell.Style // under the picker's query
	focus      tcell.Style // the picker's selected row
	match      tcell.Style // a matched rune in a row
	special    theme.Style // layer: a matched rune, over any row's style
	focusMatch tcell.Style // a matched rune in the selected row
	inactive   tcell.Style // the preview's "<binary file>" and the like
	directory  tcell.Style // a folder in the explorer and its preview

	treeDir   theme.Style // layer: a folder's name in the file tree
	treeFocus theme.Style // layer: the tree's cursor row while it has focus
	window    tcell.Style // the line between the tree and the text
}

func newUI(th *theme.Theme) ui {
	base := th.Get("ui.background").Patch(th.Get("ui.text"))
	focus := base.Patch(th.Get("ui.text.focus"))
	// a matched rune: the theme's "special", bold, like Helix
	special := th.Get("special").Patch(theme.Style{Attrs: tcell.AttrBold})
	return ui{
		th:                 th,
		scopes:             map[string]theme.Style{},
		base:               base,
		cursorline:         base.Patch(th.Get("ui.cursorline.primary")),
		selection:          th.Get("ui.selection").Patch(th.Get("ui.selection.primary")),
		occurrence:         occurrenceStyle(th),
		cursor:             modeCursorStyle(th, "normal", true),
		cursorInsert:       modeCursorStyle(th, "insert", true),
		cursorSelect:       modeCursorStyle(th, "select", true),
		selection2:         th.Get("ui.selection"),
		cursor2:            modeCursorStyle(th, "normal", false),
		cursor2Insert:      modeCursorStyle(th, "insert", false),
		cursor2Select:      modeCursorStyle(th, "select", false),
		linenr:             base.Patch(th.Get("ui.gutter")).Patch(th.Get("ui.linenr")).Tcell(),
		linenrSel:          base.Patch(th.Get("ui.gutter.selected")).Patch(th.Get("ui.linenr.selected")).Tcell(),
		statusline:         base.Patch(th.Get("ui.statusline")).Tcell(),
		statuslineInactive: base.Patch(th.Get("ui.statusline")).Patch(th.Get("ui.statusline.inactive")).Tcell(),
		modeNormal:         base.Patch(th.Get("ui.statusline")).Patch(th.Get("ui.statusline.normal")).Tcell(),
		statuslineInsert:   base.Patch(th.Get("ui.statusline")).Patch(th.Get("ui.statusline.insert")).Tcell(),
		branch:             base.Patch(th.Get("ui.statusline")).Patch(th.Get("ui.cursorline.primary")).Tcell(),
		errMsg:             base.Patch(th.Get("error")).Tcell(),

		popupInfo:  base.Patch(th.Get("ui.popup.info")).Tcell(),
		textInfo:   base.Patch(th.Get("ui.popup.info")).Patch(th.Get("ui.text.info")).Tcell(),
		separator:  base.Patch(th.Get("ui.background.separator")).Tcell(),
		focus:      focus.Tcell(),
		match:      base.Patch(special).Tcell(),
		special:    special,
		focusMatch: focus.Patch(special).Tcell(),
		inactive:   base.Patch(th.Get("ui.text.inactive")).Tcell(),
		directory:  base.Patch(th.Get("ui.text.directory")).Tcell(),

		treeDir:   th.Get("ui.text.directory"),
		treeFocus: th.Get("ui.cursorline.primary").Patch(th.Get("ui.text.focus")),
		window:    base.Patch(th.Get("ui.window")).Tcell(),
	}
}

// scope is the theme's style for a highlight scope like "keyword.control";
// the zero Style for "" (plain text), which patches nothing.
func (u *ui) scope(name string) theme.Style {
	if name == "" {
		return theme.Style{}
	}
	s, ok := u.scopes[name]
	if !ok {
		s = u.th.Get(name)
		u.scopes[name] = s
	}
	return s
}

// sign is the style of a diagnostic's mark in the gutter: the theme's
// error, warning, info or hint over the gutter's own.
func (u *ui) sign(severity int, gutter tcell.Style) tcell.Style {
	name := [...]string{"error", "error", "warning", "info", "hint"}[min(max(severity, 0), 4)]
	fg := u.th.Get(name).Fg
	return gutter.Foreground(fg)
}

// diffMark is the gutter bar of a line that differs from the last commit,
// as Helix draws it: a bar for added and changed lines, a line over the
// one after a removal, in the theme's diff.plus, diff.delta and diff.minus.
func (u *ui) diffMark(kind vcs.Kind, gutter tcell.Style) (rune, tcell.Style) {
	switch kind {
	case vcs.Added:
		return '▍', gutter.Foreground(u.th.Get("diff.plus.gutter").Fg)
	case vcs.Removed:
		return '▔', gutter.Foreground(u.th.Get("diff.minus.gutter").Fg)
	}
	return '▍', gutter.Foreground(u.th.Get("diff.delta.gutter").Fg)
}

// modeCursorStyle is the cursor block's style in a mode, built as Helix does:
// the theme's "ui.cursor" with the mode's, the primary cursor's and the
// primary cursor's in that mode laid over it. A theme that styles none
// of them leaves the terminal's own cursor to show it in Helix; we draw
// the block ourselves, so it gets reversed colors.
func modeCursorStyle(th *theme.Theme, mode string, primary bool) theme.Style {
	// one scope, the most specific the theme sets, as in Helix: layering
	// them would add up modifiers, and a theme's "reversed" on ui.cursor
	// would flip the colors of its own ui.cursor.primary.normal
	scope := "ui.cursor." + mode
	if primary {
		scope = "ui.cursor.primary." + mode
	}
	s := th.Get(scope)
	if s == (theme.Style{}) {
		s = theme.Style{Attrs: tcell.AttrReverse}
	}
	return s
}

// occurrenceStyle is the theme's "ui.highlight", the mark on the other
// places of the symbol under the cursor. Many themes give it the
// selection's own background, and then every place looks selected: that
// one is underlined instead.
func occurrenceStyle(th *theme.Theme) theme.Style {
	hl := th.Get("ui.highlight")
	sel := th.Get("ui.selection").Patch(th.Get("ui.selection.primary"))
	if hl.Bg == tcell.ColorDefault || sel.Bg == tcell.ColorDefault {
		return hl
	}
	if close(hl.Bg, sel.Bg) || (hl.Bg.IsRGB() && sel.Bg.IsRGB() && contrast(hl.Bg, sel.Bg) < occurrenceContrast) {
		hl.Bg = tcell.ColorDefault
		hl.Underline = tcell.UnderlineStyleSolid
	}
	return hl
}
