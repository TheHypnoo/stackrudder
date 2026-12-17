package orders

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestRefund(t *testing.T) {
	path := filepath.Join(t.TempDir(), "orders.json")
	b, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Add(Order{ID: "a", Customer: "ana", Cents: 500}); err != nil {
		t.Fatal(err)
	}
	if err := b.Refund("a"); err != nil {
		t.Fatal(err)
	}
	if b, err = Open(path); err != nil {
		t.Fatal(err)
	}
	if err := b.Refund("a"); !errors.Is(err, ErrRefunded) {
		t.Fatal(err)
	}
}
