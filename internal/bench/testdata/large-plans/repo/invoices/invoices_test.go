package invoices

import (
	"testing"

	"example.com/app/customers"
)

func TestNext(t *testing.T) {
	c := customers.Customer{ID: "ana", Plan: "pro", CycleStart: "2026-01-05"}
	inv, after, err := Next(c)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Date != "2026-02-05" || inv.TotalCents != 2900 || after.CycleStart != "2026-02-05" {
		t.Fatalf("got %+v, %+v", inv, after)
	}
}
