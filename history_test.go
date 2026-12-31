package motion

import "testing"

func TestHistoryUndoRedo(t *testing.T) {
	var h History
	if h.CanUndo() || h.CanRedo() {
		t.Fatal("fresh history should be empty")
	}
	if _, ok := h.Undo([]rune("x"), 0, 1); ok {
		t.Fatal("undo on empty history should return false")
	}
	if _, ok := h.Redo([]rune("x"), 0, 1); ok {
		t.Fatal("redo on empty history should return false")
	}

	cur := []rune("v0")
	h.Save(cur, 0)
	cur[1] = '1' // mutate caller slice to verify aliasing safety
	h.Save([]rune("v1"), 1)
	h.Save([]rune("v2"), 2)

	snap, ok := h.Undo([]rune("v3"), 3, 1)
	if !ok || string(snap.Text) != "v2" || snap.Cursor != 2 {
		t.Fatalf("undo 1: got (%q, %d) ok=%v", string(snap.Text), snap.Cursor, ok)
	}
	// Mutating returned snapshot must not corrupt stored stack.
	snap.Text[1] = 'X'

	snap, ok = h.Undo([]rune("v2"), 2, 2)
	if !ok || string(snap.Text) != "v0" || snap.Cursor != 0 {
		t.Fatalf("undo 2: got (%q, %d) ok=%v", string(snap.Text), snap.Cursor, ok)
	}
	if h.CanUndo() {
		t.Fatal("undo stack should be empty")
	}

	snap, ok = h.Redo(snap.Text, snap.Cursor, 2)
	if !ok || string(snap.Text) != "v2" || snap.Cursor != 2 {
		t.Fatalf("redo 2: got (%q, %d) ok=%v", string(snap.Text), snap.Cursor, ok)
	}

	// Saving a new state truncates redo stack.
	h.Save(snap.Text, snap.Cursor)
	if h.CanRedo() {
		t.Fatal("Save should clear redo stack")
	}

	// maxSize trims oldest snapshots.
	h.Clear()
	h.SetMaxSize(2)
	h.Save([]rune("a"), 0)
	h.Save([]rune("b"), 1)
	h.Save([]rune("c"), 2)
	snap, ok = h.Undo([]rune("d"), 3, 10)
	if !ok || string(snap.Text) != "b" || snap.Cursor != 1 {
		t.Fatalf("maxSize undo: got (%q, %d) ok=%v, want (\"b\", 1)", string(snap.Text), snap.Cursor, ok)
	}
}

func TestEngineUndoRedoVsVisualLowercase(t *testing.T) {
	var e Engine
	text := []rune("HELLO")

	r := e.Process(text, 0, 'u')
	if r.Kind != ResultUndo || r.Count != 1 {
		t.Errorf("normal u: got %+v", r)
	}
	e.Process(text, 0, '3')
	r = e.Process(text, 0, KeyCtrlR)
	if r.Kind != ResultRedo || r.Count != 3 {
		t.Errorf("3 ctrl+r: got %+v", r)
	}

	// In visual mode, u must still lowercase selection.
	e.Process(text, 0, 'v')
	e.Process(text, 0, 'l')
	r = e.Process(text, 1, 'u')
	if r.Kind != ResultExecute || r.Op != OpLowerCase {
		t.Errorf("visual u: got %+v, want OpLowerCase", r)
	}
}
