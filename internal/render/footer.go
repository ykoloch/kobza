package render

import (
	"fmt"
	"unicode/utf8"

	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/lang"
	"github.com/ykoloch/kobza/internal/mode"
)

// branchIcon is the Nerd Font git-branch glyph: it needs a Nerd Font in
// the terminal, as the Zig port did.
const branchIcon = '\ue0a0'

// Status is what the footer shows besides the mode: the statusline's
// items, then the bottom row's command line or message.
type Status struct {
	Path   string // as typed; "" for a scratch buffer
	Branch string // "" outside a git repository
	Lang   lang.Lang

	Cmdline string // typed after ':'; shown in command mode only
	Message string // a command's result, shown outside command mode
	IsError bool   // Message is an error: painted in the theme's error color
}

// drawStatusline paints row y as the statusline's bar, edge to edge: the
// mode chip at its left end, the git branch chip if any, then the file's
// path or "[scratch]"; the language sits at the right end, like VSCode's.
func drawStatusline(scr tcell.Screen, u *ui, y int, st Status, m mode.Mode) {
	width, _ := scr.Size()
	for x := range width {
		scr.SetContent(x, y, ' ', nil, u.statusline)
	}

	start := setString(scr, 0, y, fmt.Sprintf(" %s ", m), u.modeNormal)
	if st.Branch != "" {
		start = setString(scr, start, y, fmt.Sprintf(" %c %s ", branchIcon, st.Branch), u.branch)
	}
	path := st.Path
	if path == "" {
		path = "[scratch]"
	}
	setString(scr, start, y, fmt.Sprintf(" %s ", path), u.statusline)

	if st.Lang.Name != "" {
		s := fmt.Sprintf(" %c %s ", st.Lang.Icon, st.Lang.Name)
		setString(scr, width-utf8.RuneCountInString(s), y, s, u.statusline)
	}
}

// drawCommandLine paints row y, the footer's bottom one: ':' and the
// typed line with a cursor after it in command mode, else the message.
func drawCommandLine(scr tcell.Screen, u *ui, y int, st Status, m mode.Mode) {
	if m == mode.Command {
		end := setString(scr, 0, y, ":"+st.Cmdline, u.base.Tcell())
		scr.SetContent(end, y, ' ', nil, u.base.Patch(u.cursor).Tcell())
		return
	}
	style := u.base.Tcell()
	if st.IsError {
		style = u.errMsg
	}
	setString(scr, 0, y, st.Message, style)
}

// setString writes s on row y from column x, one cell per rune, and
// returns the column right after it, where the next piece can start.
func setString(scr tcell.Screen, x, y int, s string, style tcell.Style) int {
	for _, r := range s {
		scr.SetContent(x, y, r, nil, style)
		x++
	}
	return x
}
