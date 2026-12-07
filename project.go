package main

import "github.com/ykoloch/kobza/internal/picker"

// openFilePicker opens the fuzzy file picker over the project: the
// workspace root found from the working directory.
func (a *App) openFilePicker() {
	root := picker.Workspace(".")
	a.picker = picker.New(root, picker.Files(root, picker.MaxFiles))
}
