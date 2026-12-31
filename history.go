package motion

import "slices"

const defaultMaxHistory = 1000

// Snapshot captures a text buffer and cursor position for undo/redo.
type Snapshot struct {
	Text   []rune
	Cursor int
}

// History manages undo and redo snapshot stacks for a text buffer.
// The zero value is ready to use with defaultMaxHistory entries.
type History struct {
	undo    []Snapshot
	redo    []Snapshot
	maxSize int
}

func (h *History) limit() int {
	if h.maxSize > 0 {
		return h.maxSize
	}
	return defaultMaxHistory
}

// SetMaxSize configures the maximum number of undo snapshots retained.
// Non-positive values reset to defaultMaxHistory.
func (h *History) SetMaxSize(maxSize int) {
	h.maxSize = maxSize
	lim := h.limit()
	if len(h.undo) > lim {
		h.undo = append([]Snapshot(nil), h.undo[len(h.undo)-lim:]...)
	}
}

// Save records a snapshot before a mutation and clears the redo stack.
// The text slice is cloned so later edits do not alias stored snapshots.
func (h *History) Save(text []rune, cursor int) {
	snap := Snapshot{Text: cloneRunes(text), Cursor: cursor}
	h.undo = append(h.undo, snap)
	lim := h.limit()
	if len(h.undo) > lim {
		h.undo = append([]Snapshot(nil), h.undo[len(h.undo)-lim:]...)
	}
	h.redo = h.redo[:0]
}

// Undo steps back count entries (at least 1), pushing current and intermediate
// states onto the redo stack. Returns a cloned snapshot and true if anything was undone.
func (h *History) Undo(curText []rune, curCursor int, count int) (Snapshot, bool) {
	steps := min(max(count, 1), len(h.undo))
	if steps == 0 {
		return Snapshot{}, false
	}

	state := Snapshot{Text: cloneRunes(curText), Cursor: curCursor}
	for range steps {
		h.redo = append(h.redo, state)
		top := h.undo[len(h.undo)-1]
		h.undo = h.undo[:len(h.undo)-1]
		state = top
	}
	return Snapshot{Text: cloneRunes(state.Text), Cursor: state.Cursor}, true
}

// Redo steps forward count entries (at least 1), pushing current and intermediate
// states back onto the undo stack. Returns a cloned snapshot and true if anything was redone.
func (h *History) Redo(curText []rune, curCursor int, count int) (Snapshot, bool) {
	steps := min(max(count, 1), len(h.redo))
	if steps == 0 {
		return Snapshot{}, false
	}

	state := Snapshot{Text: cloneRunes(curText), Cursor: curCursor}
	for range steps {
		h.undo = append(h.undo, state)
		top := h.redo[len(h.redo)-1]
		h.redo = h.redo[:len(h.redo)-1]
		state = top
	}
	return Snapshot{Text: cloneRunes(state.Text), Cursor: state.Cursor}, true
}

// Clear drops all undo and redo snapshots.
func (h *History) Clear() {
	h.undo = h.undo[:0]
	h.redo = h.redo[:0]
}

// CanUndo reports whether at least one undo snapshot is available.
func (h *History) CanUndo() bool {
	return len(h.undo) > 0
}

// CanRedo reports whether at least one redo snapshot is available.
func (h *History) CanRedo() bool {
	return len(h.redo) > 0
}

func cloneRunes(src []rune) []rune {
	if len(src) == 0 {
		return []rune{}
	}
	return slices.Clone(src)
}
