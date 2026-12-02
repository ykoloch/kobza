// Package theme loads Helix-format themes and resolves scopes to styles.
package theme

import tcell "github.com/gdamore/tcell/v2"

// Style is a partial style, one layer of a cell: a zero field is "not set",
// so patching it over another layer changes only what it sets.
type Style struct {
	Fg, Bg         tcell.Color // ColorDefault: not set
	Underline      tcell.UnderlineStyle
	UnderlineColor tcell.Color
	Attrs          tcell.AttrMask // modifiers to switch on
}

// Patch lays over on top of s: set colors replace, modifiers add up.
func (s Style) Patch(over Style) Style {
	if over.Fg != tcell.ColorDefault {
		s.Fg = over.Fg
	}
	if over.Bg != tcell.ColorDefault {
		s.Bg = over.Bg
	}
	if over.Underline != tcell.UnderlineStyleNone {
		s.Underline = over.Underline
	}
	if over.UnderlineColor != tcell.ColorDefault {
		s.UnderlineColor = over.UnderlineColor
	}
	s.Attrs |= over.Attrs
	return s
}

// Tcell converts s to the style tcell paints with; unset colors become the
// terminal's own.
func (s Style) Tcell() tcell.Style {
	st := tcell.StyleDefault.Foreground(s.Fg).Background(s.Bg).Attributes(s.Attrs)
	ul := s.Underline
	if ul == tcell.UnderlineStyleNone && s.Attrs&tcell.AttrUnderline != 0 {
		ul = tcell.UnderlineStyleSolid // the "underlined" modifier
	}
	if ul != tcell.UnderlineStyleNone {
		st = st.Underline(ul, s.UnderlineColor)
	}
	return st
}
