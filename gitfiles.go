package main

import (
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/ykoloch/kobza/internal/picker"
	"github.com/ykoloch/kobza/internal/vcs"
)

// changeLabels are the picker's first column, as Helix words it.
var changeLabels = map[vcs.ChangeKind]string{
	vcs.FileUntracked: "+ untracked",
	vcs.FileAdded:     "+ added",
	vcs.FileChanged:   "~ modified",
	vcs.FileDeleted:   "- deleted",
	vcs.FileRenamed:   "> renamed",
	vcs.FileConflict:  "x conflict",
}

// changeScopes colors the first column like the gutter's change bars.
var changeScopes = map[string]string{
	"+ untracked": "diff.plus", "+ added": "diff.plus", "~ modified": "diff.delta",
	"- deleted": "diff.minus", "> renamed": "diff.delta", "x conflict": "error",
}

// changedFilePicker is space g: the files git says changed in the working
// folder's repository, with what happened to each; Enter opens one.
func (a *App) changedFilePicker() {
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	changes, err := vcs.Status(".")
	if err != nil {
		a.msg = message{text: err.Error(), err: true}
		return
	}
	if len(changes) == 0 {
		a.msg = message{text: "no changed files"}
		return
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })

	rows := make([][]string, len(changes))
	for i, c := range changes {
		path := displayPath(c.Path, cwd, home)
		if c.Kind == vcs.FileRenamed && c.From != "" {
			path = displayPath(c.From, cwd, home) + " -> " + path
		}
		rows[i] = []string{changeLabels[c.Kind], path}
	}
	head, items := picker.Table([]string{"change", "path"}, rows)
	byItem := map[string]vcs.Change{}
	for i, it := range items {
		byItem[it] = changes[i]
	}

	a.picker = picker.NewListPreview(items, func(item string) picker.Preview {
		c := byItem[item]
		if c.Kind == vcs.FileDeleted {
			return picker.Preview{Note: "<deleted>"}
		}
		data, err := readHead(c.Path, 1<<20)
		if err != nil {
			return picker.Preview{Note: "<unreadable>"}
		}
		if len(data) == 0 {
			return picker.Preview{Note: "<empty file>"}
		}
		pv := picker.TextPreview(c.Path, data, 0)
		pv.Marked = false // the top of the file, nothing in it to point at
		return pv
	})
	a.picker.Header = head
	a.picker.Tint = picker.FirstColumn(changeScopes)
	a.hooks.onPick = func(item string) bool {
		c := byItem[item]
		if c.Kind == vcs.FileDeleted {
			a.msg = message{text: "deleted: " + displayPath(c.Path, cwd, home), err: true}
			return false
		}
		a.open(cwdRelative(c.Path))
		return false
	}
}

// readHead is the first n bytes of the file at path.
func readHead(path string, n int) ([]byte, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, int64(n)))
}
