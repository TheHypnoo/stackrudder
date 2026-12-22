// Package invoices builds and prints the monthly invoices.
package invoices

import (
	"fmt"
	"io"
	"time"

	"example.com/app/customers"
	"example.com/app/money"
	"example.com/app/plans"
)

// Line is one charge of an invoice.
type Line struct {
	Text  string `json:"text"`
	Cents int    `json:"cents"`
}

// Invoice is what a customer owes for one cycle.
type Invoice struct {
	Customer   string `json:"customer"`
	Date       string `json:"date"`
	Lines      []Line `json:"lines"`
	TotalCents int    `json:"total_cents"`
}

// Next builds the invoice that opens the customer's next cycle. It also returns
// the customer as they are once that invoice is issued.
func Next(c customers.Customer) (Invoice, customers.Customer, error) {
	plan, err := plans.Get(c.Plan)
	if err != nil {
		return Invoice{}, c, err
	}
	_, start, err := c.Cycle()
	if err != nil {
		return Invoice{}, c, err
	}
	c.CycleStart = start.Format(time.DateOnly)
	end := start.AddDate(0, 1, -1).Format(time.DateOnly)
	inv := Invoice{Customer: c.ID, Date: c.CycleStart}
	inv.add(fmt.Sprintf("%s plan, %s to %s", plan.Name, c.CycleStart, end), plan.PriceCents)
	if c.BalanceCents != 0 {
		// A credit larger than the invoice keeps its rest for later.
		applied := max(c.BalanceCents, -inv.TotalCents)
		inv.add("Plan changes", applied)
		c.BalanceCents -= applied
	}
	return inv, c, nil
}

func (i *Invoice) add(text string, cents int) {
	i.Lines = append(i.Lines, Line{Text: text, Cents: cents})
	i.TotalCents += cents
}

// Write prints the invoice.
func Write(out io.Writer, i Invoice) {
	fmt.Fprintf(out, "Invoice for %s, %s\n", i.Customer, i.Date)
	for _, l := range i.Lines {
		fmt.Fprintf(out, "  %s: %s\n", l.Text, money.Format(l.Cents))
	}
	fmt.Fprintf(out, "Total: %s\n", money.Format(i.TotalCents))
}
