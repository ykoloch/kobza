package main

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	tcell "github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/config"
)

// pumpUntil runs the functions the language server posts, as the editor's
// loop does, until cond holds.
func pumpUntil(t *testing.T, scr tcell.SimulationScreen, events chan tcell.Event, cond func() bool) {
	t.Helper()
	deadline := time.After(60 * time.Second)
	for !cond() {
		select {
		case ev := <-events:
			if in, ok := ev.(*tcell.EventInterrupt); ok {
				if f, ok := in.Data().(func()); ok {
					f()
				}
			}
		case <-time.After(20 * time.Millisecond):
		case <-deadline:
			t.Fatal("timed out")
		}
	}
}

func labels(a *App) string {
	if a.lc == nil {
		return ""
	}
	var l []string
	for _, c := range a.lc.shown {
		l = append(l, c.item.Label)
	}
	return strings.Join(l, " ")
}

// goApp opens a Go file with gopls behind it and puts the app in insert
// mode on its blank last body line.
func goApp2(t *testing.T) (*App, tcell.SimulationScreen, chan tcell.Event) {
	t.Helper()
	if _, err := exec.LookPath("gopls"); err != nil {
		t.Skip("gopls not installed")
	}
	src := "package p\n\ntype S struct{ Name string; Age int }\n\nfunc mk() S { return S{} }\n\nfunc take(count int) {}\n\nfunc g() {\n\ts := mk()\n\t\n}\n"
	a := bufDir(t, map[string]string{"go.mod": "module p\n\ngo 1.21\n", "p.go": src})
	a.cfg = config.Default()
	a.cfg.Editor.LSP.DisplayInlayHints = true
	scr := tcell.NewSimulationScreen("")
	require.NoError(t, scr.Init())
	scr.SetSize(80, 24)
	a.scr = scr
	events := make(chan tcell.Event, 100)
	go func() {
		for {
			ev := scr.PollEvent()
			if ev == nil {
				return
			}
			events <- ev
		}
	}()
	t.Cleanup(scr.Fini)
	run(a, "o p.go")
	a.syncLSP()
	cl := a.lsp.client
	require.NotNil(t, cl)
	t.Cleanup(cl.Shutdown)
	pumpUntil(t, scr, events, cl.CanComplete)
	a.sel = cursorAt(strings.Index(src, "\t\n}") + 1)
	typeKeys(a, "i")
	return a, scr, events
}

// The real thing: after a dot the popup shows the struct's fields.
func TestCompletionFieldsWithGopls(t *testing.T) {
	a, scr, ev := goApp2(t)
	typeKeys(a, "s.")
	pumpUntil(t, scr, ev, func() bool { return a.lc != nil })
	require.Contains(t, labels(a), "Name")
	require.Contains(t, labels(a), "Age")
}

// Letters typed before the answer comes don't throw it away.
func TestCompletionTypingAheadWithGopls(t *testing.T) {
	a, scr, ev := goApp2(t)
	typeKeys(a, "s.Na")
	pumpUntil(t, scr, ev, func() bool { return a.lc != nil })
	require.Equal(t, "Name", labels(a))
}

// The value of a new variable: two letters of a function's name give it.
func TestCompletionAfterAssignWithGopls(t *testing.T) {
	a, scr, ev := goApp2(t)
	typeKeys(a, "x := mk")
	pumpUntil(t, scr, ev, func() bool { return a.lc != nil })
	require.Contains(t, labels(a), "mk")
}

// A variable that holds a function's result completes its fields.
func TestCompletionOfResultWithGopls(t *testing.T) {
	a, scr, ev := goApp2(t)
	typeKeys(a, "res := mk()")
	key(a, tcell.KeyEnter)
	typeKeys(a, "res.")
	pumpUntil(t, scr, ev, func() bool { return a.lc != nil })
	require.Contains(t, labels(a), "Name")
}

// A struct literal completes the field names.
func TestCompletionInLiteralWithGopls(t *testing.T) {
	a, scr, ev := goApp2(t)
	typeKeys(a, "v := S{Na")
	pumpUntil(t, scr, ev, func() bool { return a.lc != nil })
	require.Contains(t, labels(a), "Name")
}

// With hints on, gopls tells the types of variables and the names of
// arguments; they come through as hints on the right lines.
func TestInlayHintsWithGopls(t *testing.T) {
	a, scr, ev := goApp2(t)
	typeKeys(a, "x := mk()")
	key(a, tcell.KeyEsc)
	a.height = 20
	pumpUntil(t, scr, ev, func() bool {
		a.syncLSP()
		a.refreshHints()
		return len(a.inlayFor(a.buf).hints) > 0
	})
	found := false
	for _, h := range a.inlayFor(a.buf).hints {
		if h.hint.Kind == 1 && h.hint.Text == "S" || strings.Contains(h.hint.Text, "S") {
			found = true
		}
	}
	require.True(t, found, "the type of x: %v", a.inlayFor(a.buf).hints)
}

// Accepting a function with parameters from gopls: its snippet puts the
// cursor inside the parentheses, not after them.
func TestCompletionSnippetWithGopls(t *testing.T) {
	a, scr, ev := goApp2(t)
	typeKeys(a, "tak")
	pumpUntil(t, scr, ev, func() bool { return a.lc != nil && len(labels(a)) > 0 })
	for {
		key(a, tcell.KeyTab)
		if a.lc.shown[a.lc.idx].item.Label == "take" {
			break
		}
	}
	key(a, tcell.KeyEnter)
	require.Contains(t, a.buf.String(), "take(")
	// either the default of the parameter is selected, or the cursor is inside
	require.Equal(t, byte('('), a.buf.Bytes()[a.sel.Primary().From()-1], "the cursor sits just after the open paren")
}
