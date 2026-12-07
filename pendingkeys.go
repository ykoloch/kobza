package main

import "strconv"

// pendingKeys is what the editor is waiting on, as the keys that were typed
// for it: the count, then the prefix and the keys after it, like Helix
// shows at the right of the bottom row. "2" while a count is typed, "g"
// after g, "2mi" after 2, m and i. Empty when it waits for nothing.
func (a *App) pendingKeys() string {
	out := ""
	switch {
	case a.count > 0:
		out = strconv.Itoa(a.count)
	// the count was typed before a prefix and has been taken in by it
	case a.pending != 0 && a.counted && a.objCount > 0:
		out = strconv.Itoa(a.objCount)
	}
	switch a.pending {
	case 0:
	case ' ':
		out += "␣"
	case pendingInner:
		out += "mi"
	case pendingAround:
		out += "ma"
	case pendingSurAdd:
		out += "ms"
	case pendingSurDelete:
		out += "md"
	case pendingSurOld:
		out += "mr"
	case pendingSurNew:
		out += "mr" + string(a.surOld)
	case pendingWindow:
		out += "C-w"
	default:
		out += string(a.pending)
	}
	return out
}
