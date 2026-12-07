package main

import "github.com/ykoloch/kobza/internal/picker"

// openFilePicker opens the fuzzy file picker over the project: the
// workspace root found from the working directory.
func (a *App) openFilePicker() {
	root := a.root()
	a.picker = picker.New(root, picker.Files(root, picker.MaxFiles))
}

// root is the project: the folder the editor was opened on, if one was
// given ("kobza ." is that folder, not the repository around it), else the
// workspace found from the working directory.
func (a *App) root() string {
	if a.projectRoot != "" {
		return a.projectRoot
	}
	return picker.Workspace(".")
}
