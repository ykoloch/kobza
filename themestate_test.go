package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The theme chosen with :theme is remembered for the next start.
func TestThemeRemembered(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	require.Equal(t, "", savedThemeName())

	a := newText("x")
	require.NoError(t, a.setTheme("dracula"))
	a.rememberTheme()
	require.Equal(t, "dracula", savedThemeName())

	run(a, "theme onedark")
	require.Equal(t, "onedark", savedThemeName())
}
