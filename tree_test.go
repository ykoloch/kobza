package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
)

// treeProject makes a git project in a temp dir, enters it and returns an
// App on scratch.
func treeProject(t *testing.T) *App {
	t.Helper()
	t.Chdir(t.TempDir())
	for _, f := range []string{".git/HEAD", "top.go", "sub/in.go"} {
		require.NoError(t, os.MkdirAll(filepath.Dir(f), 0o755))
		require.NoError(t, os.WriteFile(f, []byte("x"), 0o644))
	}
	return &App{buf: text.New(nil)}
}

// space e goes round: hidden -> shown and focused; Esc hands focus to the
// text, the tree stays; space e focuses it again, and from the tree hides it.
func TestTreeToggle(t *testing.T) {
	a := treeProject(t)
	typeKeys(a, " e")
	require.True(t, a.treeShown)
	require.True(t, a.treeFocus)

	pressKey(a, tcell.KeyEsc)
	require.True(t, a.treeShown, "Esc keeps it")
	require.False(t, a.treeFocus)

	typeKeys(a, " e")
	require.True(t, a.treeFocus, "refocused, not hidden")
	typeKeys(a, " e")
	require.False(t, a.treeShown)
	require.False(t, a.treeFocus)
}

// Focused, the tree takes j/k/l/h and Enter; Enter on a file opens it
// and gives focus back to the text. Edit keys don't reach the text.
func TestTreeKeys(t *testing.T) {
	a := treeProject(t)
	typeKeys(a, " e")
	typeKeys(a, "l") // sub/ opens
	require.Len(t, a.tree.Rows(), 3)

	typeKeys(a, "j")
	typeKeys(a, "id") // swallowed: no insert mode, no edit
	require.Zero(t, a.mode)
	pressKey(a, tcell.KeyEnter)
	require.Equal(t, filepath.Join("sub", "in.go"), a.path)
	require.False(t, a.treeFocus)
	require.True(t, a.treeShown)

	// back in the text, keys are text keys again
	typeKeys(a, "i")
	require.NotZero(t, a.mode)
}

// Opening a file over unsaved changes goes to a new buffer; the edit stays
// in the old one.
func TestTreeOpenUnsaved(t *testing.T) {
	a := treeProject(t)
	typeKeys(a, "ix")
	pressKey(a, tcell.KeyEsc)
	typeKeys(a, " e")
	typeKeys(a, "j") // top.go
	pressKey(a, tcell.KeyEnter)
	require.False(t, a.msg.err)
	require.Equal(t, "top.go", a.path)
	require.Len(t, a.docs, 2)
}

// ':' still works from the tree: :q quits.
func TestTreeCommand(t *testing.T) {
	a := treeProject(t)
	typeKeys(a, " e:q")
	require.True(t, enter(a))
}

// space E opens the folders down to the buffer's file and selects it; on
// a scratch buffer it shows the tree and says there's nothing to reveal.
func TestTreeReveal(t *testing.T) {
	a := treeProject(t)
	typeKeys(a, " E")
	require.True(t, a.treeShown)
	require.True(t, a.msg.err, "scratch")

	pressKey(a, tcell.KeyEsc)
	typeKeys(a, ":o sub/in.go")
	enter(a)
	typeKeys(a, " E")
	r, ok := a.tree.Selected()
	require.True(t, ok)
	require.Equal(t, "in.go", r.Name)
	require.True(t, a.treeFocus)
}

// The hint box's e row tells what space e does next: open, focus, close.
func TestTreeSpaceMenu(t *testing.T) {
	a := treeProject(t)
	eRow := func() string { return a.spaceMenu().Rows[2][1] }
	require.Equal(t, "Open file tree", eRow())
	typeKeys(a, " e")
	require.Equal(t, "Close file tree", eRow())
	pressKey(a, tcell.KeyEsc)
	require.Equal(t, "Focus file tree", eRow())
}

// / in the focused tree starts a filter: typed letters, j and k included,
// go to the query and narrow the tree to the files that match.
func TestTreeFilterTyping(t *testing.T) {
	a := treeProject(t)
	typeKeys(a, " e")
	typeKeys(a, "/")
	require.True(t, a.tree.Filtering())

	typeKeys(a, "in")
	require.Equal(t, "in", a.tree.Query())
	require.Len(t, a.tree.Rows(), 2, "sub/ and in.go")
	require.Zero(t, a.mode, "not a command")
}

// Enter on a file opens it, closes the filter and gives focus back.
func TestTreeFilterEnterOpens(t *testing.T) {
	a := treeProject(t)
	typeKeys(a, " e/")
	typeKeys(a, "in.go")
	pressKey(a, tcell.KeyEnter)

	require.Equal(t, filepath.Join("sub", "in.go"), a.path)
	require.False(t, a.treeFocus)
	require.False(t, a.tree.FilterActive())
}

// Esc drops the filter first; a second Esc gives focus back to the text.
func TestTreeFilterEsc(t *testing.T) {
	a := treeProject(t)
	typeKeys(a, " e/in")
	pressKey(a, tcell.KeyEsc)
	require.False(t, a.tree.FilterActive())
	require.True(t, a.treeFocus)
	require.Len(t, a.tree.Rows(), 2, "the whole tree is back: sub/, top.go")

	pressKey(a, tcell.KeyEsc)
	require.False(t, a.treeFocus)
}

// Enter on a folder accepts the filter instead; the narrowed tree can be
// walked with j and k, and / goes back to typing.
func TestTreeFilterAcceptAndEdit(t *testing.T) {
	a := treeProject(t)
	typeKeys(a, " e/")
	typeKeys(a, "sub")
	// the cursor is on the best match: sub/ is a folder, so Enter accepts
	a.tree.Move(-5)
	pressKey(a, tcell.KeyEnter)
	require.False(t, a.tree.Filtering())
	require.True(t, a.tree.FilterActive())

	typeKeys(a, "j")
	r, _ := a.tree.Selected()
	require.Equal(t, "in.go", r.Name)

	typeKeys(a, "/")
	require.True(t, a.tree.Filtering())
	typeKeys(a, "x")
	require.Equal(t, "subx", a.tree.Query())
}

// Space and ':' are text in the query, not the space menu or a command.
func TestTreeFilterSpaceIsText(t *testing.T) {
	a := treeProject(t)
	typeKeys(a, " e/a b:")
	require.Equal(t, "a b:", a.tree.Query())
	require.Nil(t, a.picker)
	require.Zero(t, a.mode)
}

// Ctrl+N and Ctrl+P move like j and k; H closes every open folder and
// leaves the cursor on the top-level row that held it.
func TestTreeCtrlNPAndCollapseAll(t *testing.T) {
	a := treeProject(t)
	typeKeys(a, " e")
	typeKeys(a, "l") // sub/ opens: sub, in.go, top.go
	pressKey(a, tcell.KeyCtrlN)
	r, _ := a.tree.Selected()
	require.Equal(t, "in.go", r.Name)
	pressKey(a, tcell.KeyCtrlP)
	r, _ = a.tree.Selected()
	require.Equal(t, "sub", r.Name)

	pressKey(a, tcell.KeyCtrlN) // in.go, inside sub
	typeKeys(a, "H")
	require.Len(t, a.tree.Rows(), 2, "sub/ and top.go, closed")
	r, _ = a.tree.Selected()
	require.Equal(t, "sub", r.Name)
}
