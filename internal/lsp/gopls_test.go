package lsp

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// pump runs what the client posts, the way the editor's loop does, until
// cond holds or time runs out.
func pump(t *testing.T, posted chan func(), cond func() bool) {
	t.Helper()
	deadline := time.After(60 * time.Second)
	for !cond() {
		select {
		case f := <-posted:
			f()
		case <-deadline:
			t.Fatal("timed out")
		}
	}
}

// The real thing, against gopls if it is installed: the handshake, a
// document, its diagnostics, hover and go-to-definition.
func TestGopls(t *testing.T) {
	if _, err := exec.LookPath("gopls"); err != nil {
		t.Skip("gopls not installed")
	}
	root := t.TempDir()
	src := "package p\n\nfunc f() int { return 1 }\n\nfunc g() { _ = f(); var unused int }\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module p\n\ngo 1.21\n"), 0o644))
	file := filepath.Join(root, "p.go")
	require.NoError(t, os.WriteFile(file, []byte(src), 0o644))

	posted := make(chan func(), 100)
	cl, err := Start([]string{"gopls"}, root, func(f func()) { posted <- f })
	require.NoError(t, err)
	defer cl.Shutdown()

	var diags []Diagnostic
	cl.OnDiagnostics = func(path string, ds []Diagnostic) {
		if path == file {
			diags = ds
		}
	}
	cl.Open(file, "go", []byte(src))

	// `var unused int` is declared and not used
	pump(t, posted, func() bool { return len(diags) > 0 })
	require.Contains(t, diags[0].Message, "unused")
	require.Equal(t, 4, diags[0].Range.Start.Line)

	// definition of the f in f() on line 4
	var locs []Location
	var done bool
	cl.Goto(Definition, file, Position{Line: 4, Character: 16}, func(l []Location, err error) {
		require.NoError(t, err)
		locs, done = l, true
	})
	pump(t, posted, func() bool { return done })
	require.Len(t, locs, 1)
	require.Equal(t, URI(file), locs[0].URI)
	require.Equal(t, 2, locs[0].Range.Start.Line)

	var hover string
	done = false
	cl.Hover(file, Position{Line: 4, Character: 16}, func(s string, err error) { hover, done = s, true })
	pump(t, posted, func() bool { return done })
	require.Contains(t, hover, "func f() int")

	// the symbols of the file: f and g, both functions
	var syms []Symbol
	done = false
	cl.DocumentSymbols(file, func(s []Symbol, err error) { require.NoError(t, err); syms, done = s, true })
	pump(t, posted, func() bool { return done })
	require.Len(t, syms, 2)
	require.Equal(t, "f", syms[0].Name)
	require.Equal(t, KindFunction, syms[0].Kind)

	// formatting a badly spaced file gives edits (blocks, so not on the pump)
	fileBad := filepath.Join(root, "bad.go")
	badSrc := "package p\nfunc  g( ){}\n"
	require.NoError(t, os.WriteFile(fileBad, []byte(badSrc), 0o644))
	cl.Open(fileBad, "go", []byte(badSrc))
	fmtEdits, err := cl.Format(fileBad, 4, false, 30*time.Second)
	require.NoError(t, err)
	require.NotEmpty(t, fmtEdits)

	// completing "fmt.Pri" offers Println; blocks like Format, so off the pump
	fileC := filepath.Join(root, "c.go")
	cSrc := "package p\n\nimport \"fmt\"\n\nfunc zz() { fmt.Pri }\n"
	require.NoError(t, os.WriteFile(fileC, []byte(cSrc), 0o644))
	cl.Open(fileC, "go", []byte(cSrc))
	require.True(t, cl.CanComplete())
	require.Contains(t, cl.TriggerCharacters(), ".")
	var labels []string
	answered := false
	cl.Complete(fileC, Position{Line: 4, Character: 19}, "", func(items []CompletionItem, err error) {
		require.NoError(t, err)
		for _, it := range items {
			labels = append(labels, it.Label)
		}
		answered = true
	})
	pump(t, posted, func() bool { return answered })
	require.Contains(t, labels, "Println")

	// renaming f touches its definition and its use
	var edits map[string][]TextEdit
	done = false
	cl.Rename(file, Position{Line: 2, Character: 5}, "h", func(e map[string][]TextEdit, err error) { require.NoError(t, err); edits, done = e, true })
	pump(t, posted, func() bool { return done })
	require.Len(t, edits[URI(file)], 2)

	// signature help inside "f(" asks for f's parameters
	sigFile := filepath.Join(root, "s.go")
	sigSrc := "package p\n\nfunc h(a int, b string) {}\n\nfunc k() { h(1, ) }\n"
	require.NoError(t, os.WriteFile(sigFile, []byte(sigSrc), 0o644))
	cl.Open(sigFile, "go", []byte(sigSrc))
	require.True(t, cl.CanSignatureHelp())
	var sig *Signature
	done = false
	cl.SignatureHelp(sigFile, Position{Line: 4, Character: 16}, func(s *Signature, err error) { require.NoError(t, err); sig, done = s, true })
	pump(t, posted, func() bool { return done })
	require.NotNil(t, sig)
	require.Contains(t, sig.Label, "h(a int, b string)")
	require.Equal(t, "b string", sig.Label[sig.Start:sig.End])

	// the other places of f: its definition and its call
	var hl []Highlight
	done = false
	cl.DocumentHighlight(file, Position{Line: 2, Character: 5}, func(h []Highlight, err error) { require.NoError(t, err); hl, done = h, true })
	pump(t, posted, func() bool { return done })
	require.Len(t, hl, 2)

	// the name that can be renamed, and code actions on the unused var
	var ph string
	var supported bool
	done = false
	cl.PrepareRename(file, Position{Line: 2, Character: 5}, func(r *Range, p string, ok bool, err error) { ph, supported, done = p, ok, true })
	pump(t, posted, func() bool { return done })
	require.True(t, supported)
	_ = ph

	var acts []CodeAction
	done = false
	cl.CodeActions(file, Range{Start: Position{Line: 4, Character: 0}, End: Position{Line: 4, Character: 30}}, diags, func(a []CodeAction, err error) { require.NoError(t, err); acts, done = a, true })
	pump(t, posted, func() bool { return done })
	require.NotEmpty(t, acts)
}
