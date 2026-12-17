package editor

import "testing"

func TestUndoRedo(t *testing.T) {
	e := New("hello")
	e.Replace(5, 0, "!")
	if e.Text() != "hello!" || !e.Modified() {
		t.Fatal(e.Text())
	}
	if !e.Undo() || e.Text() != "hello" || e.Modified() {
		t.Fatal(e.Text())
	}
	if !e.Redo() || e.Text() != "hello!" {
		t.Fatal(e.Text())
	}
}
