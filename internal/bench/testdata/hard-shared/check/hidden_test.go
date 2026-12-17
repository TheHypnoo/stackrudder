package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"example.com/app/account"
	"example.com/app/loyalty"
	"example.com/app/orders"
	"example.com/app/report"
)

func open(t *testing.T, path string) *orders.Book {
	t.Helper()
	b, err := orders.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The file holds one order refunded by the current version, 700 cents, and two open ones.
func book(t *testing.T) (*orders.Book, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "orders.json")
	old := `[{"id":"a","customer":"ana","cents":1000},{"id":"b","customer":"ana","cents":250},{"id":"old","customer":"ana","cents":700,"refunded":true}]`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	return open(t, path), path
}

func state(t *testing.T, b *orders.Book, revenue, points int, csv string) {
	t.Helper()
	if got := report.Revenue(b); got != revenue {
		t.Errorf("revenue %d, want %d", got, revenue)
	}
	if got := loyalty.Points(b, "ana"); got != points {
		t.Errorf("points %d, want %d", got, points)
	}
	if got := report.CSV(b); got != "id,paid,refunded\n"+csv {
		t.Errorf("csv %q, want %q", got, csv)
	}
}

func TestHiddenOldFile(t *testing.T) {
	b, _ := book(t)
	state(t, b, 1250, 12, "a,1000,0\nb,250,0\nold,700,700\n")
	if err := b.Refund("old"); !errors.Is(err, orders.ErrRefunded) {
		t.Errorf("refund: %v", err)
	}
	if err := b.RefundPart("old", 1); err == nil {
		t.Error("an old full refund was refunded again")
	}
}

func TestHiddenParts(t *testing.T) {
	b, path := book(t)
	for _, cents := range []int{300, 150} {
		if err := b.RefundPart("a", cents); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []int{0, -5, 551} {
		if err := b.RefundPart("a", bad); err == nil {
			t.Errorf("refunded %d of 550", bad)
		}
	}
	if err := b.RefundPart("nope", 1); !errors.Is(err, orders.ErrNotFound) {
		t.Errorf("unknown order: %v", err)
	}
	for range 2 {
		state(t, b, 800, 7, "a,1000,450\nb,250,0\nold,700,700\n")
		b = open(t, path)
	}
	if err := b.RefundPart("a", 550); err != nil {
		t.Fatal(err)
	}
	if err := b.Refund("a"); !errors.Is(err, orders.ErrRefunded) {
		t.Errorf("refund after the last part: %v", err)
	}
	for range 2 {
		state(t, b, 250, 2, "a,1000,1000\nb,250,0\nold,700,700\n")
		b = open(t, path)
	}
}

func TestHiddenRest(t *testing.T) {
	b, path := book(t)
	if err := b.RefundPart("a", 999); err != nil {
		t.Fatal(err)
	}
	if err := b.Refund("a"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		state(t, b, 250, 2, "a,1000,1000\nb,250,0\nold,700,700\n")
		b = open(t, path)
	}
}

func TestHiddenClose(t *testing.T) {
	b, _ := book(t)
	if err := b.RefundPart("a", 400); err != nil {
		t.Fatal(err)
	}
	if got, err := account.Close(b, "ana"); err != nil || got != 850 {
		t.Errorf("returned %d, %v, want 850", got, err)
	}
	state(t, b, 0, 0, "a,1000,1000\nb,250,250\nold,700,700\n")
}

func TestHiddenFailedSave(t *testing.T) {
	b, path := book(t)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil { // cannot be written as a file
		t.Fatal(err)
	}
	if err := b.RefundPart("a", 300); err == nil {
		t.Fatal("no error")
	}
	state(t, b, 1250, 12, "a,1000,0\nb,250,0\nold,700,700\n")
}
