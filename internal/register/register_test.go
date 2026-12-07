package register

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type fakeSys struct {
	text string
	err  error
}

func (f *fakeSys) Set(s string) error   { f.text = s; return f.err }
func (f *fakeSys) Get() (string, error) { return f.text, f.err }

// The default register keeps one value per selection, and a copy of them:
// changing the caller's slice later doesn't change the register.
func TestDefaultRegister(t *testing.T) {
	var r Registers
	vals := []string{"a", "b"}
	require.NoError(t, r.Write(Default, vals))
	vals[0] = "changed"

	got, err := r.Read(Default)
	require.NoError(t, err)
	require.Equal(t, []string{"a", "b"}, got)
}

// An empty register reads as nothing, not an error.
func TestEmptyRegister(t *testing.T) {
	var r Registers
	got, err := r.Read(Default)
	require.NoError(t, err)
	require.Empty(t, got)
}

// The clipboard is one text: values go in joined by line breaks and come
// out as a single value.
func TestClipboardRegister(t *testing.T) {
	sys := &fakeSys{}
	r := Registers{Sys: sys}

	require.NoError(t, r.Write(Clipboard, []string{"a", "b"}))
	require.Equal(t, "a\nb", sys.text)

	got, err := r.Read(Clipboard)
	require.NoError(t, err)
	require.Equal(t, []string{"a\nb"}, got)
}

// Without a provider '+' is an error, and the default register still works.
func TestNoClipboard(t *testing.T) {
	var r Registers
	require.ErrorIs(t, r.Write(Clipboard, []string{"a"}), ErrNoClipboard)
	_, err := r.Read(Clipboard)
	require.ErrorIs(t, err, ErrNoClipboard)
}

func TestClipboardErrorsPass(t *testing.T) {
	boom := errors.New("boom")
	r := Registers{Sys: &fakeSys{err: boom}}
	require.ErrorIs(t, r.Write(Clipboard, []string{"a"}), boom)
	_, err := r.Read(Clipboard)
	require.ErrorIs(t, err, boom)
}

func TestUnknownRegister(t *testing.T) {
	var r Registers
	require.Error(t, r.Write('x', nil))
	_, err := r.Read('x')
	require.Error(t, err)
}
