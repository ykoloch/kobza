package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ykoloch/kobza/internal/config"
	"github.com/ykoloch/kobza/internal/view"
)

func configDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	old := view.ScrollOff
	t.Cleanup(func() { view.ScrollOff = old })
	return filepath.Join(dir, "kobza", "config.toml")
}

// :config-open shows the config file in a buffer; with no file yet the
// folder is made, so that :w has somewhere to write.
func TestConfigOpen(t *testing.T) {
	path := configDir(t)
	a := bufDir(t, map[string]string{"f": "x"})
	run(a, "config-open")
	require.Equal(t, path, a.path)
	require.DirExists(t, filepath.Dir(path))
	require.NoFileExists(t, path, "opening makes no file")

	// an existing file is read as it is
	require.NoError(t, os.WriteFile(path, []byte("theme = \"ao\"\n"), 0o644))
	b := bufDir(t, map[string]string{"f": "x"})
	run(b, "config-open")
	require.Equal(t, "theme = \"ao\"\n", string(b.buf.Bytes()))
}

// :config-reload applies what the file says now, theme, options and all.
func TestConfigReload(t *testing.T) {
	path := configDir(t)
	a := bufDir(t, map[string]string{"f": "x"})
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("theme = \"ao\"\n[editor]\nscrolloff = 2\nline-number = \"relative\"\n"), 0o644))

	run(a, "config-reload")
	require.False(t, a.msg.err, a.msg.text)
	require.Equal(t, "ao", a.themeName)
	require.Equal(t, 2, view.ScrollOff)
	require.True(t, a.cfg.Editor.RelativeLineNumbers())
}

// A broken file, or a theme that doesn't exist, leaves everything as it was.
func TestConfigReloadKeepsOldOnError(t *testing.T) {
	path := configDir(t)
	a := bufDir(t, map[string]string{"f": "x"})
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, a.setTheme(config.DefaultTheme))
	a.cfg = config.Default()
	a.cfg.Editor.Scrolloff = 7

	require.NoError(t, os.WriteFile(path, []byte("theme = "), 0o644))
	run(a, "config-reload")
	require.True(t, a.msg.err)
	require.Equal(t, 7, a.cfg.Editor.Scrolloff)
	require.Equal(t, config.DefaultTheme, a.themeName)

	require.NoError(t, os.WriteFile(path, []byte("theme = \"no_such_theme\"\n[editor]\nscrolloff = 1\n"), 0o644))
	run(a, "config-reload")
	require.True(t, a.msg.err)
	require.Equal(t, 7, a.cfg.Editor.Scrolloff, "the old options stay")
	require.Equal(t, config.DefaultTheme, a.themeName)
}
