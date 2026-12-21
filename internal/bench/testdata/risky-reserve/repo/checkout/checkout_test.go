package checkout

import (
	"testing"

	"example.com/app/inventory"
)

func TestPlace(t *testing.T) {
	s := inventory.New(map[string]int{"a": 5, "b": 1})
	if err := Place(s, []Line{{"a", 2}, {"b", 1}}); err != nil {
		t.Fatal(err)
	}
	if s.Available("a") != 3 || s.Available("b") != 0 {
		t.Fatalf("a=%d b=%d", s.Available("a"), s.Available("b"))
	}
}

func TestPlaceRollsBack(t *testing.T) {
	s := inventory.New(map[string]int{"a": 5})
	if err := Place(s, []Line{{"a", 2}, {"gone", 1}}); err == nil {
		t.Fatal("want an error")
	}
	if s.Available("a") != 5 {
		t.Fatalf("a=%d", s.Available("a"))
	}
}
