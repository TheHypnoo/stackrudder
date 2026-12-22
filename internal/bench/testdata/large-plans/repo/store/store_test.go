package store

import (
	"errors"
	"path/filepath"
	"testing"

	"example.com/app/customers"
)

func TestAddAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "billing.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ana := customers.Customer{ID: "ana", Name: "Ana", Plan: "basic", CycleStart: "2026-01-01"}
	if err := s.Add(ana); err != nil {
		t.Fatal(err)
	}
	if err := s.Add(ana); !errors.Is(err, customers.ErrExists) {
		t.Fatalf("second add: %v", err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Customer("ana"); err != nil || got != ana {
		t.Fatalf("got %+v, %v", got, err)
	}
}
