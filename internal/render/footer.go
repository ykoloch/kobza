package render

import (
	"fmt"
	"github.com/ykoloch/kobza/internal/highlight"
	"github.com/ykoloch/kobza/internal/markdown"
	"unicode/utf8"

	tcell "github.com/gdamore/tcell/v2"

	"github.com/ykoloch/kobza/internal/lang"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/tree"
	"github.com/ykoloch/kobza/internal/vcs"
	"github.com/ykoloch/kobza/internal/view"
)

// branchIcon is the Nerd Font git-branch glyph: it needs a Nerd Font in
// the terminal, as the Zig port did.
const branchIcon = '\ue0a0'

// Status is what the frame shows besides the buffer and the mode: the
// statusline's items, the bottom row's command line or message, and the
// overlays open over the text.
type Status struct {
	Path   string // as typed; "" for a scratch buffer
	Branch string // "" outside a git repository
	Lang   lang.Lang
	// unsaved changes: "[+]" after the path
	Modified bool

	Spans highlight.Spans // the text's syntax scopes; zero for none
	// the worst diagnostic's severity (1 error .. 4 hint) by line, for the
	// gutter's sign column
	Signs map[int]int
	// how each line differs from the last commit, for the gutter bar after
	// the line numbers
	Git map[int]vcs.Kind
	// the diagnostics to underline, as byte ranges of the text
	Diags []Diag
	// the function or type the cursor is in, for the statusline
	Scope string
	// documentation to show in a box at the cursor, one entry per line
	Hover []markdown.Line
	// the first line of Hover shown
	HoverTop int
	// the command line candidates above the statusline; nil for none
	Complete *Complete
	// Menu is the language server's popup under the cursor in insert mode
	Menu *Complete
	// Signature is the signature of the call being typed, shown above the cursor
	Signature *Signature
	// Occurrences are byte ranges [start, end) to mark, the symbol under the
	// cursor elsewhere in the text
	Occurrences [][2]int
	// Hints are inlay hints by the byte offset they sit before: dimmed text
	// drawn inside the line that is not in the buffer
	Hints map[int][]Hint
	// Folds are the folded lines: hidden, with a note on the line above
	Folds *view.Folds
	// Wrap is how long lines are broken; its Width is set per window. TopSub
	// is the row of the top line the window starts at, when it is wrapped.
	Wrap    view.Wrap
	TopSub  int
	Tabs    []Tab  // the open buffers; the bufferline shows when there are two
	Cmdline string // typed after ':'; shown in command mode only
	Prompt  string // the label before it; empty means ":"
	Message string // a command's result, shown outside command mode
	// the count and the keys of a command that is not finished, shown at
	// the right of the bottom row outside command mode
	Pending string
	IsError bool // Message is an error: painted in the theme's error color

	// overlays over the text area, nil when closed
	Info   *Info
	Picker *picker.Picker

	// Relative numbers the lines by their distance from the cursor's line,
	// which keeps its own number; not while typing in Insert mode, and not
	// in a window without the cursor
	Relative bool

	// the file tree on the left, nil when hidden; TreeFocus: keys go to it
	Tree      *tree.Tree
	TreeWidth int // columns it asks for; 0: the default
	TreeFocus bool

	// the windows, when the text area is cut in more than one; nil for one
	Windows *Windows
}

// drawStatusline paints row y as the statusline's bar, edge to edge: the
// mode chip at its left end, the git branch chip if any, then the file's
// path or "[scratch]" and "[+]" if modified; the cursor's line:col and the
// language sit at the right end, like VSCode's.
func drawStatusline(scr tcell.Screen, u *ui, y int, st Status, m mode.Mode, pos string) {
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
	if st.Modified {
		path += " [+]"
	}
	start = setString(scr, start, y, fmt.Sprintf(" %s ", path), u.statusline)
	if st.Scope != "" {
		setString(scr, start, y, fmt.Sprintf(" › %s ", st.Scope), u.statusline)
	}

	right := fmt.Sprintf(" %s ", pos)
	if st.Lang.Name != "" {
		right += fmt.Sprintf(" %c %s ", st.Lang.Icon, st.Lang.Name)
	}
	setString(scr, width-utf8.RuneCountInString(right), y, right, u.statusline)
}

// drawInactiveStatusline paints the bar of a window without the cursor:
// the file's path and "[+]" on the theme's inactive statusline, no mode.
func drawInactiveStatusline(scr tcell.Screen, u *ui, y int, st Status) {
	width, _ := scr.Size()
	for x := range width {
		scr.SetContent(x, y, ' ', nil, u.statuslineInactive)
	}
	path := st.Path
	if path == "" {
		path = "[scratch]"
	}
	if st.Modified {
		path += " [+]"
	}
	setString(scr, 0, y, fmt.Sprintf(" %s ", path), u.statuslineInactive)
}

// drawCommandLine paints row y, the footer's bottom one: ':' and the
// typed line with a cursor after it in command mode, else the message.
func drawCommandLine(scr tcell.Screen, u *ui, y int, st Status, m mode.Mode) {
	if m == mode.Command {
		label := st.Prompt
		if label == "" {
			label = ":"
		}
		end := setString(scr, 0, y, label+st.Cmdline, u.base.Tcell())
		scr.SetContent(end, y, ' ', nil, u.base.Patch(u.cursor).Tcell())
		return
	}
	style := u.base.Tcell()
	if st.IsError {
		style = u.errMsg
	}
	end := setString(scr, 0, y, st.Message, style)

	// the keys typed so far, in a column of their own at the right, the
	// last of them when there are more than fit; not over the message
	width, _ := scr.Size()
	keys := []rune(st.Pending)
	if len(keys) > pendingWidth {
		keys = keys[len(keys)-pendingWidth:]
	}
	if at := width - pendingWidth; len(keys) > 0 && at > end {
		setString(scr, at, y, string(keys), u.base.Tcell())
	}
}

// pendingWidth is the columns the pending keys get at the right of the
// bottom row, as in Helix.
const pendingWidth = 10

// setString writes s on row y from column x, one cell per rune, and
// returns the column right after it, where the next piece can start.
func setString(scr tcell.Screen, x, y int, s string, style tcell.Style) int {
	for _, r := range s {
		scr.SetContent(x, y, r, nil, style)
		x++
	}
	return x
}

// Diag is a diagnostic's place in the text: bytes [Start, End), and its
// severity, 1 (error) to 4 (hint).
type Diag struct {
	Start, End int
	Severity   int
	Message    string
	Tags       []int // LSP tags: 1 unnecessary, 2 deprecated
}

// diagScope is the theme scope of the worst diagnostic over byte off, ""
// if none covers it.
func (st Status) diagScope(off int) string {
	worst := 0
	for _, d := range st.Diags {
		if off >= d.Start && off < d.End && (worst == 0 || d.Severity < worst) {
			worst = d.Severity
		}
	}
	if worst == 0 {
		return ""
	}
	return [...]string{"", "diagnostic.error", "diagnostic.warning", "diagnostic.info", "diagnostic.hint"}[min(worst, 4)]
}

// diagTagScopes are the extra theme scopes of the tags of the diagnostics
// over byte off: unused code is faded, deprecated code struck out.
func (st Status) diagTagScopes(off int) (scopes [2]string) {
	for _, d := range st.Diags {
		if off < d.Start || off >= d.End {
			continue
		}
		for _, t := range d.Tags {
			switch t {
			case 1:
				scopes[0] = "diagnostic.unnecessary"
			case 2:
				scopes[1] = "diagnostic.deprecated"
			}
		}
	}
	return scopes
}

// Signature is a function signature with the parameter being typed marked
// by Start..End bytes of Text.
type Signature struct {
	Text       string
	Start, End int
}

// Hint is an inlay hint: text shown in the code, with its padding.
type Hint struct {
	Text     string
	Kind     int // 1 type, 2 parameter
	PadLeft  bool
	PadRight bool
}

// Complete is the command line's completion popup: the candidates for the
// word being typed, and the one chosen (-1 for none).
type Complete struct {
	Items []CompleteItem
	Index int
	// for the text popup: columns from the cursor back to where the
	// word being completed starts
	Prefix int
}

// CompleteItem is a candidate with what it does, if known.
type CompleteItem struct{ Text, Doc string }
