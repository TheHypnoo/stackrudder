package ui

import "testing"

func TestTitle(t *testing.T) {
	if got := Title("Quarterly report"); got != "Quarterly report" {
		t.Fatalf("got %q", got)
	}
}
