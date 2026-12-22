package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestInvoiceAndStatement(t *testing.T) {
	t.Setenv("BILLING_DATA", filepath.Join(t.TempDir(), "billing.json"))
	var out strings.Builder
	for _, args := range [][]string{
		{"add-customer", "ana", "Ana", "basic", "2026-01-01"},
		{"invoice", "ana"},
		{"statement", "ana"},
	} {
		if err := Run(args, &out); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.HasSuffix(out.String(), "2026-02-01 9.00\nSum: 9.00\n") {
		t.Fatalf("got %q", out.String())
	}
}
