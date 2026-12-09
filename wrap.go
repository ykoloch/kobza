package main

import (
	"github.com/ykoloch/kobza/internal/layout"
	"github.com/ykoloch/kobza/internal/render"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/view"
)

// wrapOptions is how the config says long lines are wrapped; the width
// is the window's, set where it is known.
func (a *App) wrapOptions() view.Wrap {
	sw := a.cfg.Editor.SoftWrap
	return view.Wrap{On: sw.Enable, MaxWrap: sw.MaxWrap, MaxIndent: sw.MaxIndentRetain, Indicator: sw.WrapIndicator}
}

// layoutOf is how buf lies in a window paneW columns wide: the same
// width the window is drawn with, so the scroll and the cursor agree
// with the screen.
func (a *App) layoutOf(buf *text.Buffer, folds *view.Folds, paneW int) view.Layout {
	wrap := a.wrapOptions()
	wrap.Width = render.TextWidth(paneW, 0, buf.LineCount())
	return view.Layout{Buf: buf, Folds: folds, Wrap: wrap}
}

// activeRect is the place of the window with the cursor.
func (a *App) activeRect() layout.Rect {
	if a.wins.tree == nil {
		return a.windowArea()
	}
	return a.windowRects()[a.wins.active]
}

// layout is how the live buffer lies in the window with the cursor.
func (a *App) layout() view.Layout {
	return a.layoutOf(a.buf, &a.folds, a.activeRect().W)
}

// follow scrolls the window with the cursor so the cursor's row is on it,
// with the margins around it.
func (a *App) follow() {
	l := a.layout()
	cursorRow, _ := l.RowOf(a.sel.Primary().Cursor(a.buf))
	top := l.Scroll(view.Pos{Line: a.top, Sub: a.topSub}, a.height, cursorRow)
	a.top, a.topSub = top.Line, top.Sub
}
