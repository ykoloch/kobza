// Package mode names the editor's modes, shared by the key handling and
// the statusline.
package mode

// Mode is the editor's current mode; the zero value is Normal.
type Mode int

const (
	Normal Mode = iota
	Insert
	Command
	Select
)

// String is the mode's statusline label.
func (m Mode) String() string {
	switch m {
	case Normal:
		return "NORMAL"
	case Insert:
		return "INSERT"
	case Command:
		return "COMMAND"
	case Select:
		return "SELECT"
	}
	return ""
}
