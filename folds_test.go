package main

import (
	"github.com/ykoloch/kobza/internal/highlight"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/view"
)

// j and k step over a fold as over one line.
func TestVerticalSkipsFold(t *testing.T) {
	a := newText("a\nb\nc\nd\ne\n")
	a.folds.Add(view.Fold{Start: 1, End: 3})
	typeKeys(a, "j")
	line, _ := a.buf.LineOf(a.sel.Primary().Cursor(a.buf))
	require.Equal(t, 1, line, "onto the fold's first line")
	typeKeys(a, "j")
	line, _ = a.buf.LineOf(a.sel.Primary().Cursor(a.buf))
	require.Equal(t, 4, line, "over the hidden lines")
	typeKeys(a, "k")
	line, _ = a.buf.LineOf(a.sel.Primary().Cursor(a.buf))
	require.Equal(t, 1, line, "and back")
	typeKeys(a, "2k")
	line, _ = a.buf.LineOf(a.sel.Primary().Cursor(a.buf))
	require.Equal(t, 0, line, "stops at the top")
}

const foldSrc = "package p\n\nfunc f() {\n\tif true {\n\t\treturn\n\t}\n}\n\nfunc g() {\n\tx := 1\n}\n"

func foldApp() *App { return &App{buf: text.New([]byte(foldSrc)), path: "x.go"} }

func folded(a *App) []view.Fold { return a.folds.All() }

// zc folds the innermost block around the cursor and takes the cursor to
// its first line; zo opens it; za toggles.
func TestFoldCloseOpenToggle(t *testing.T) {
	a := foldApp()
	a.sel = cursorAt(strings.Index(foldSrc, "return"))
	typeKeys(a, "zc")
	require.Len(t, folded(a), 1)
	require.Equal(t, 3, folded(a)[0].Start, "the if block, not the function")
	require.Equal(t, 3, a.cursorLine(), "the cursor on the fold's first line")

	typeKeys(a, "zo")
	require.Zero(t, a.folds.Len())

	typeKeys(a, "za")
	require.Equal(t, 1, a.folds.Len())
	typeKeys(a, "za")
	require.Zero(t, a.folds.Len(), "toggled back")

	// zc again around the same place goes outward: the function
	a.sel = cursorAt(strings.Index(foldSrc, "return"))
	typeKeys(a, "zczc")
	require.Equal(t, 1, a.folds.Len(), "the function holds the if")
	require.Equal(t, 2, folded(a)[0].Start)
}

// zM closes the top-level folds, zR opens all.
func TestFoldAll(t *testing.T) {
	a := foldApp()
	typeKeys(a, "zM")
	require.Equal(t, 2, a.folds.Len(), "f and g; the if is inside f")
	typeKeys(a, "zR")
	require.Zero(t, a.folds.Len())
}

// A fold follows the text when lines are added above it, and goes when
// its first line is changed.
func TestFoldsSync(t *testing.T) {
	a := foldApp()
	typeKeys(a, "zM")
	a.sel = cursorAt(0)
	a.buf.Insert(0, []byte("// new\n"))
	a.syncFolds()
	require.Equal(t, 2, a.folds.Len())
	require.Equal(t, 3, folded(a)[0].Start, "moved one line down")

	a.buf.Insert(a.buf.Offset(3, 0), []byte("X"))
	a.syncFolds()
	require.Equal(t, 1, a.folds.Len(), "the changed header's fold is gone")
}

func TestFoldNoTree(t *testing.T) {
	a := &App{buf: text.New([]byte("x\ny\n")), path: "n.txt"}
	typeKeys(a, "zc")
	require.True(t, a.msg.err)
}

// A selection over several lines folds as it is, in a file without a
// syntax tree too; the cursor goes to the first line, select mode ends.
func TestFoldSelection(t *testing.T) {
	a := &App{buf: text.New([]byte("a\nb\nc\nd\ne\n")), path: "n.txt"}
	a.sel = text.Single(text.Range{Anchor: 2, Head: 7}) // "b\nc\nd" with the \n after d: lines 1..3
	typeKeys(a, "zc")
	require.Equal(t, 1, a.folds.Len())
	f := folded(a)[0]
	require.Equal(t, 1, f.Start)
	require.Equal(t, 3, f.End)
	require.Equal(t, 1, a.cursorLine())

	// ending at a line's start doesn't take that line
	b := &App{buf: text.New([]byte("a\nb\nc\nd\n")), path: "n.txt"}
	b.sel = text.Single(text.Range{Anchor: 0, Head: 4}) // "a\nb\n"
	typeKeys(b, "zc")
	require.Equal(t, 1, folded(b)[0].End)

	// one line: not a selection to fold; no tree, so the message
	c := &App{buf: text.New([]byte("abc\n")), path: "n.txt"}
	c.sel = text.Single(text.Range{Anchor: 0, Head: 2})
	typeKeys(c, "zc")
	require.Zero(t, c.folds.Len())
	require.True(t, c.msg.err)
}

// "kobza <dir>" makes that folder the project: the tree shows it, even
// when it sits inside a bigger repository.
func TestProjectRootIsTheGivenFolder(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o755))
	sub := filepath.Join(dir, "pkg", "inner")
	require.NoError(t, os.MkdirAll(sub, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(sub, "a.go"), []byte("x"), 0o644))
	t.Chdir(sub)

	a := &App{buf: text.New(nil)}
	require.Equal(t, dir, a.root(), "without a folder given: the repository root")

	a.projectRoot = sub
	a.showTree()
	require.Equal(t, sub, a.tree.Root)
	require.True(t, a.treeShown && a.treeFocus, "the tree is up and has the focus")
	require.Equal(t, sub, a.root())
}

// Folds come back when a file is reopened with the same content, and not
// when it has changed.
func TestFoldsPersist(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	file := filepath.Join(t.TempDir(), "a.go")
	src := "func f() {\n\tx\n}\n"
	require.NoError(t, os.WriteFile(file, []byte(src), 0o644))

	a := &App{buf: text.New([]byte(src)), path: file}
	a.docs = []*doc{{buf: a.buf, path: file}}
	a.saved = a.buf.Version()
	a.addFold(highlight.LineRange{Start: 0, End: 2})
	a.saveAllFolds()

	b := &App{buf: text.New([]byte(src)), path: file}
	b.restoreFolds()
	require.Equal(t, 1, b.folds.Len())
	require.Equal(t, 2, b.folds.All()[0].End)

	require.NoError(t, os.WriteFile(file, []byte("// new\n"+src), 0o644))
	c := &App{buf: text.New([]byte("// new\n" + src)), path: file}
	c.restoreFolds()
	require.Zero(t, c.folds.Len(), "the file changed: no folds")
}
