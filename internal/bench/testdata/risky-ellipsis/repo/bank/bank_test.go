package bank

import "testing"

func TestReferenceShort(t *testing.T) {
	if got := Reference("inv-1"); got != "INV-1" {
		t.Fatalf("got %q", got)
	}
}
