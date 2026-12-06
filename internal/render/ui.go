package render

import (
	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/theme"
)

// ui holds what Draw paints with, resolved from the theme once per frame.
// Text-area entries are layers, patched per cell; gutter ones are final.
type ui struct {
	base         theme.Style // background + text
	cursorline   theme.Style // base + the cursor line's band
	selection    theme.Style // layer over the line
	cursor       theme.Style // layer over everything, in normal mode
	cursorInsert theme.Style // the same layer in insert mode
	linenr       tcell.Style
	linenrSel    tcell.Style // the cursor line's gutter
	statusline   tcell.Style
	modeNormal   tcell.Style // the mode chip, over statusline
	// the whole bar, chip included, in insert mode
	statuslineInsert tcell.Style
	// the git branch chip: the cursor line's band over the bar
	branch tcell.Style
	errMsg tcell.Style // an error in the footer's bottom row
}

func newUI(th *theme.Theme) ui {
	base := th.Get("ui.background").Patch(th.Get("ui.text"))
	return ui{
		base:             base,
		cursorline:       base.Patch(th.Get("ui.cursorline.primary")),
		selection:        th.Get("ui.selection.primary"),
		cursor:           th.Get("ui.cursor.primary.normal"),
		cursorInsert:     th.Get("ui.cursor.primary.insert"),
		linenr:           base.Patch(th.Get("ui.gutter")).Patch(th.Get("ui.linenr")).Tcell(),
		linenrSel:        base.Patch(th.Get("ui.gutter.selected")).Patch(th.Get("ui.linenr.selected")).Tcell(),
		statusline:       base.Patch(th.Get("ui.statusline")).Tcell(),
		modeNormal:       base.Patch(th.Get("ui.statusline")).Patch(th.Get("ui.statusline.normal")).Tcell(),
		statuslineInsert: base.Patch(th.Get("ui.statusline")).Patch(th.Get("ui.statusline.insert")).Tcell(),
		branch:           base.Patch(th.Get("ui.statusline")).Patch(th.Get("ui.cursorline.primary")).Tcell(),
		errMsg:           base.Patch(th.Get("error")).Tcell(),
	}
}
