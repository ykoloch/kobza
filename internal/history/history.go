package history

import "github.com/ykoloch/kobza/internal/text"

// entry is one point in time: the content and the selection to put back.
type entry struct {
	snap text.Snapshot
	sel  text.Selection
}

// History keeps the past (undo) and the future (redo) as two stacks.
// The zero value is ready to use.
type History struct {
	undo []entry
	redo []entry
}

// Save records the state right before an edit. The edit starts a new
// branch, so the future is dropped.
func (h *History) Save(snap text.Snapshot, sel text.Selection) {
	h.undo = append(h.undo, entry{snap: snap, sel: sel})
	h.redo = nil
}

// Undo takes the latest past state and returns it; the current state
// (snap, sel) moves to the future for Redo. False if there is no past.
func (h *History) Undo(snap text.Snapshot, sel text.Selection) (text.Snapshot, text.Selection, bool) {
	if len(h.undo) == 0 {
		return snap, sel, false
	}
	// pop
	e := h.undo[len(h.undo)-1]
	h.undo = h.undo[:len(h.undo)-1]

	// push
	h.redo = append(h.redo, entry{snap: snap, sel: sel})

	return e.snap, e.sel, true
}

// Redo is Undo's mirror: it returns the latest future state and moves the
// current one (snap, sel) back to the past. False if there is no future.
func (h *History) Redo(snap text.Snapshot, sel text.Selection) (text.Snapshot, text.Selection, bool) {
	if len(h.redo) == 0 {
		return snap, sel, false
	}
	e := h.redo[len(h.redo)-1]
	h.redo = h.redo[:len(h.redo)-1]

	// Not Save: it would drop the rest of the future.
	h.undo = append(h.undo, entry{snap: snap, sel: sel})

	return e.snap, e.sel, true
}
