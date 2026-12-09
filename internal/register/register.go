// Package register holds yanked text: the default register in memory and
// '+' for the system clipboard, like Helix.
package register

import (
	"errors"
	"fmt"
	"strings"
)

const (
	// Default is where y, d and c put text, and p reads it from.
	Default = '"'
	// Clipboard is the system clipboard, the one space y and space p use.
	Clipboard = '+'
)

// System is the system clipboard; a nil one means there is none.
type System interface {
	Set(text string) error
	Get() (string, error)
}

// ErrNoClipboard is the error of the '+' register without a provider.
var ErrNoClipboard = errors.New("no clipboard provider: install wl-clipboard or xclip (macOS has pbcopy)")

// Registers is the editor's registers. The zero value works, with no
// system clipboard until Sys is set.
type Registers struct {
	Sys System

	values []string // the default register: one value per selection
}

// Write puts values into register name. The clipboard holds one text, so
// several values are joined with a line break.
func (r *Registers) Write(name rune, values []string) error {
	switch name {
	case Default:
		r.values = append([]string(nil), values...)
		return nil
	case Clipboard:
		if r.Sys == nil {
			return ErrNoClipboard
		}
		return r.Sys.Set(strings.Join(values, "\n"))
	}
	return fmt.Errorf("unknown register %q", name)
}

// Read returns what register name holds: nothing for an empty one.
func (r *Registers) Read(name rune) ([]string, error) {
	switch name {
	case Default:
		return r.values, nil
	case Clipboard:
		if r.Sys == nil {
			return nil, ErrNoClipboard
		}
		text, err := r.Sys.Get()
		if err != nil || text == "" {
			return nil, err
		}
		return []string{text}, nil
	}
	return nil, fmt.Errorf("unknown register %q", name)
}
