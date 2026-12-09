package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ykoloch/kobza/internal/config"
	"github.com/ykoloch/kobza/internal/history"
	"github.com/ykoloch/kobza/internal/lang"
	"github.com/ykoloch/kobza/internal/layout"
	"github.com/ykoloch/kobza/internal/mode"
	"github.com/ykoloch/kobza/internal/text"
	"github.com/ykoloch/kobza/internal/tutor"
	"github.com/ykoloch/kobza/internal/view"
)

// runCommand runs a line typed after ':': its first word names the
// command, the rest are arguments. The result goes to a.msg.
func (a *App) runCommand(line string) (quit bool) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return false
	}
	name, args := fields[0], fields[1:]

	switch name {
	// q closes the window, or quits from the last one; it refuses to drop
	// unsaved changes, like Helix, and q! does it anyway
	case "q", "quit":
		return a.quitWindow(false)
	case "q!", "quit!":
		return a.quitWindow(true)
	case "qa", "quit-all":
		if a.anyModified() {
			a.msg = message{text: "unsaved changes: :w to save, :qa! to discard", err: true}
			return false
		}
		return true
	case "qa!", "quit-all!":
		return true
	// vsplit and hsplit cut the window in two, and show a file in the new one
	// if given
	case "vs", "vsplit", "hs", "hsplit", "sp", "split":
		axis := layout.SideBySide
		if name != "vs" && name != "vsplit" {
			axis = layout.Stacked
		}
		a.splitWindow(axis)
		if len(args) > 0 && a.windowCount() > 1 {
			a.open(args[0])
		}
	case "only", "on":
		a.onlyWindow()
	case "tutor":
		a.openTutor()
	case "config-open", "config", "cfg":
		a.openConfig()
	case "config-reload", "cfgr":
		a.reloadConfig()
	case "set", "set-option":
		a.setOption(args)
	case "toggle-soft-wrap", "wrap":
		a.cfg.Editor.SoftWrap.Enable = !a.cfg.Editor.SoftWrap.Enable
	// o, open, e and edit open a file in place of this one
	case "o", "open", "e", "edit":
		if len(args) == 0 {
			a.msg = message{text: "no file name: :o <path>", err: true}
			break
		}
		a.open(args[0])
	// reload discards the buffer's changes for the file on disk, like Helix
	case "insert-output", "append-output":
		cmd := strings.TrimSpace(strings.TrimPrefix(line, name))
		if cmd == "" {
			a.msg = message{text: "no command: :" + name + " <shell command>", err: true}
			break
		}
		a.insertOutput(cmd, name == "append-output")
	case "format", "fmt":
		a.format()
	case "theme":
		if len(args) == 0 {
			a.themePicker()
			break
		}
		if err := a.setTheme(args[0]); err != nil {
			a.msg = message{text: err.Error(), err: true}
		}
	case "reload", "rl":
		a.reload()
	case "w", "write":
		a.write(args)
	case "w!", "write!":
		a.writeFile(args, true)
	case "wq", "x", "write-quit":
		if !a.write(args) {
			return false
		}
		return a.quitWindow(false)
	case "wa", "write-all":
		a.writeAll()
	case "wqa", "xa", "write-quit-all":
		return a.writeAll()
	case "rla", "reload-all":
		a.reloadAll()
	case "bn", "bnext", "buffer-next":
		a.cycle(1)
	case "bp", "bprev", "buffer-previous":
		a.cycle(-1)
	case "bc", "bclose", "buffer-close":
		a.closeDoc(false)
	case "bc!", "bclose!", "buffer-close!":
		a.closeDoc(true)
	case "b", "buffer":
		if len(args) == 0 {
			a.bufferPicker()
			break
		}
		a.bufferArg(args[0])
	default:
		a.msg = message{text: fmt.Sprintf("unknown command: %s", name), err: true}
	}
	return false
}

// write saves the buffer to args[0] if given, which becomes the file's
// path, else to a.path. It reports whether the file was written.
func (a *App) write(args []string) bool { return a.writeFile(args, false) }

// writeFile is write; force writes over a file someone else changed since
// it was read, which write refuses to.
func (a *App) writeFile(args []string, force bool) bool {
	if a.practice {
		a.msg = message{text: "the tutorial is for practice: it is never saved", err: true}
		return false
	}
	if len(args) > 0 {
		a.path = args[0]
	}
	if a.path == "" {
		a.msg = message{text: "no file name: :w <path>", err: true}
		return false
	}
	if !force && a.staleOnDisk() {
		a.msg = message{text: "file changed on disk: :reload takes it, :w! overwrites it", err: true}
		return false
	}

	// format first, as Helix does; a formatter that fails doesn't stop the
	// write, the file is saved as it is
	var formatErr error
	if a.cfg.AutoFormat(lang.Detect(a.path).Name) {
		a.syncLSP()
		_, formatErr = a.formatBuffer()
	}
	content := a.buf.Bytes()
	// perm applies to a new file only: an existing one keeps its mode
	if err := os.WriteFile(a.path, content, 0o644); err != nil {
		a.msg = message{text: err.Error(), err: true}
		return false
	}
	a.saved = a.buf.Version()
	a.noteDisk(a.path, diskStamp(a.path))
	a.syncLSP()
	a.lspSaved()
	// Helix's format, 12 lines and 340 bytes: 'main.go' written, 12L 340B
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	lines := bytes.Count(content, []byte{'\n'})
	a.msg = message{text: fmt.Sprintf("'%s' written, %dL %s",
		displayPath(a.path, cwd, home), lines, humanSize(len(content)))}
	if formatErr != nil {
		a.msg = message{text: a.msg.text + " (not formatted: " + formatErr.Error() + ")", err: true}
	}
	return true
}

// displayPath shortens an absolute path like Helix: relative to cwd if
// it's inside, else with home folded to "~"; a relative one stays as is.
func displayPath(path, cwd, home string) string {
	if !filepath.IsAbs(path) {
		return path
	}
	if rel, ok := inside(path, cwd); ok {
		return rel
	}
	if rel, ok := inside(path, home); ok {
		return filepath.Join("~", rel)
	}
	return path
}

// cwdRelative makes an absolute path under cwd relative to it, the way
// it would be typed; any other path stays as is.
func cwdRelative(path string) string {
	if !filepath.IsAbs(path) {
		return path
	}
	cwd, err := os.Getwd()
	if err != nil {
		return path
	}
	if rel, ok := inside(path, cwd); ok {
		return rel
	}
	return path
}

// inside returns path relative to dir, if path lies under dir.
func inside(path, dir string) (string, bool) {
	if dir == "" {
		return "", false
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

// humanSize prints n bytes like Helix: plain bytes below 1 KiB, else one
// decimal in the largest unit that keeps the number at least 1.
func humanSize(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%dB", n)
	}
	units := []string{"B", "KiB", "MiB", "GiB"}
	size, i := float64(n), 0
	for i < len(units)-1 && size >= 1024 {
		size /= 1024
		i++
	}
	return fmt.Sprintf("%.1f%s", size, units[i])
}

// openTutor starts the tutorial: in a buffer of its own with no file behind
// it. It is for practice: whatever the student types stays in the buffer,
// is never written, and never stops the editor from quitting. Run again,
// it does not pile up copies: it goes back to the open one and starts it
// over from the first line, the edits gone.
func (a *App) openTutor() {
	a.stash()
	for i, d := range a.docs {
		if !d.practice {
			continue
		}
		a.switchTo(i)
		old := a.buf
		b := text.New(tutor.Text())
		a.buf, a.sel, a.hist, a.saved, a.top, a.topSub = b, text.Single(text.Range{}), history.History{}, b.Version(), 0, 0
		a.folds = view.Folds{}
		a.mode = mode.Normal
		a.jumps.drop(old)
		delete(a.inlays, old)
		a.stash()
		return
	}
	b := text.New(tutor.Text())
	a.addDoc(&doc{buf: b, saved: b.Version(), sel: text.Single(text.Range{}), practice: true})
}

// setOption is :set <option> <value>: it changes a setting for as long as
// the editor runs; the config file has the lasting one.
func (a *App) setOption(args []string) {
	if len(args) != 2 {
		a.msg = message{text: "usage: :set line-number absolute|relative, :set tree-width <columns>, :set soft-wrap on|off", err: true}
		return
	}
	switch key, value := args[0], args[1]; key {
	case "line-number":
		if value != config.LineNumberAbsolute && value != config.LineNumberRelative {
			a.msg = message{text: "line-number is absolute or relative", err: true}
			return
		}
		a.cfg.Editor.LineNumber = value
	case "soft-wrap":
		on, ok := map[string]bool{"on": true, "off": false, "true": true, "false": false}[value]
		if !ok {
			a.msg = message{text: "soft-wrap is on or off (or :toggle-soft-wrap)", err: true}
			return
		}
		a.cfg.Editor.SoftWrap.Enable = on
	case "tree-width":
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			a.msg = message{text: "tree-width is a number of columns, 0 for the default", err: true}
			return
		}
		a.cfg.Editor.FileTree.Width = n
	default:
		a.msg = message{text: "unknown option: " + key + " (there are line-number, tree-width and soft-wrap)", err: true}
	}
}
