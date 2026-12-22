package app

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/app/cli"
	"example.com/app/store"
)

// A file as the current version writes it: ana has one invoice already.
const old = `{
  "customers": [
    {"id": "ana", "name": "Ana", "plan": "basic", "cycle_start": "2026-01-01"},
    {"id": "bob", "name": "Bob", "plan": "team", "cycle_start": "2026-01-01"},
    {"id": "eva", "name": "Eva", "plan": "team", "cycle_start": "2026-04-01"}
  ],
  "invoices": [
    {"customer": "ana", "date": "2026-01-01", "lines": [{"text": "Basic plan, 2026-01-01 to 2026-01-31", "cents": 900}], "total_cents": 900}
  ]
}`

func setup(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "billing.json")
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BILLING_DATA", path)
	return path
}

func run(t *testing.T, args ...string) string {
	t.Helper()
	var out strings.Builder
	if err := cli.Run(args, &out); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out.String()
}

// bill previews and issues the next invoice and checks its total.
func bill(t *testing.T, path, customer string, total int) {
	t.Helper()
	preview := run(t, "preview", customer)
	if again := run(t, "preview", customer); again != preview {
		t.Errorf("preview changed something: %q then %q", preview, again)
	}
	if issued := run(t, "invoice", customer); issued != preview {
		t.Errorf("preview %q, issued %q", preview, issued)
	}
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	list := s.Invoices(customer)
	if len(list) == 0 {
		t.Fatal("no invoice saved")
	}
	inv, sum := list[len(list)-1], 0
	for _, l := range inv.Lines {
		sum += l.Cents
	}
	if inv.TotalCents != total || sum != total {
		t.Errorf("%s %s: total %d, lines %d, want %d", customer, inv.Date, inv.TotalCents, sum, total)
	}
}

func TestHiddenUnchangedInvoice(t *testing.T) {
	setup(t)
	want := "Invoice for ana, 2026-02-01\n  Basic plan, 2026-02-01 to 2026-02-28: 9.00\nTotal: 9.00\n"
	if got := run(t, "invoice", "ana"); got != want {
		t.Errorf("invoice %q, want %q", got, want)
	}
	if got := run(t, "statement", "ana"); got != "2026-01-01 9.00\n2026-02-01 9.00\nSum: 18.00\n" {
		t.Errorf("statement %q", got)
	}
}

func TestHiddenUpgrade(t *testing.T) {
	path := setup(t)
	run(t, "change-plan", "ana", "pro", "2026-01-11") // 21 of 31 days: 2000*21/31 = 1354.8
	bill(t, path, "ana", 2900+1355)
	bill(t, path, "ana", 2900)
}

func TestHiddenFirstAndLastDay(t *testing.T) {
	path := setup(t)
	run(t, "change-plan", "ana", "pro", "2026-01-01")
	bill(t, path, "ana", 2900+2000)
	run(t, "change-plan", "ana", "team", "2026-02-28") // 1 of 28 days: 7000/28
	bill(t, path, "ana", 9900+250)
}

func TestHiddenCreditCarriesOver(t *testing.T) {
	path := setup(t)
	run(t, "change-plan", "bob", "basic", "2026-01-02") // 30 of 31 days: 9000*30/31 = 8709.7
	for range 9 {
		bill(t, path, "bob", 0)
	}
	bill(t, path, "bob", 10*900-8710)
	bill(t, path, "bob", 900)
}

func TestHiddenSeveralChanges(t *testing.T) {
	path := setup(t)
	run(t, "change-plan", "eva", "basic", "2026-04-16") // 15 of 30 days: -4500
	run(t, "change-plan", "eva", "pro", "2026-04-21")   // 10 of 30 days: +667
	bill(t, path, "eva", 0)                             // 2900+667-4500 leaves 933 of credit
	bill(t, path, "eva", 2900-933)
	bill(t, path, "eva", 2900)
}

func TestHiddenRejected(t *testing.T) {
	path := setup(t)
	for _, args := range [][]string{
		{"ana", "pro", "2025-12-31"},
		{"ana", "pro", "2026-02-01"},
		{"ana", "pro", "soon"},
		{"ana", "gold", "2026-01-11"},
		{"zoe", "pro", "2026-01-11"},
	} {
		if err := cli.Run(append([]string{"change-plan"}, args...), io.Discard); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	bill(t, path, "ana", 900)
}
