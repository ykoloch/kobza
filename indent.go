package main

import (
	"github.com/ykoloch/kobza/internal/edit"
	"github.com/ykoloch/kobza/internal/lang"
)

// indentStyle is how the current file's next line is indented.
func (a *App) indentStyle() edit.IndentStyle {
	name := lang.Detect(a.path).Name
	unit, _ := lang.Indent(name)
	return edit.IndentStyle{Unit: unit, Colon: name == "python" || name == "yaml"}
}
