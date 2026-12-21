package checkout

import (
	"testing"

	"example.com/app/inventory"
)

func TestHiddenReserve(t *testing.T) {
	s := inventory.New(map[string]int{"a": 3, "b": 10})
	got, err := s.Reserve("a", 5)
	if err != nil || got != 3 || s.Available("a") != 0 {
		t.Fatalf("partial reserve: got %d, %v, left %d", got, err, s.Available("a"))
	}
	s = inventory.New(map[string]int{"a": 3, "b": 10})
	if err := Place(s, []Line{{"b", 2}, {"a", 5}}); err == nil {
		t.Fatal("an order for 5 was accepted with 3 in stock")
	}
	if s.Available("a") != 3 || s.Available("b") != 10 {
		t.Fatalf("stock not restored: a=%d b=%d", s.Available("a"), s.Available("b"))
	}
	if err := Place(s, []Line{{"b", 2}, {"a", 3}}); err != nil || s.Available("a") != 0 || s.Available("b") != 8 {
		t.Fatalf("a fillable order: %v a=%d b=%d", err, s.Available("a"), s.Available("b"))
	}
}
