// Package cli runs the billing commands.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

	"example.com/app/customers"
	"example.com/app/invoices"
	"example.com/app/money"
	"example.com/app/plans"
	"example.com/app/store"
)

var errUsage = errors.New("usage: plans | add-customer ID NAME PLAN DATE | preview CUSTOMER | invoice CUSTOMER | statement CUSTOMER | change-plan CUSTOMER PLAN DATE")

// Run executes one command and writes its result to out.
func Run(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	path := os.Getenv("BILLING_DATA")
	if path == "" {
		path = "billing.json"
	}
	s, err := store.Open(path)
	if err != nil {
		return err
	}
	switch cmd, rest := args[0], args[1:]; {
	case cmd == "plans" && len(rest) == 0:
		for _, p := range plans.All() {
			fmt.Fprintf(out, "%s %s\n", p.ID, money.Format(p.PriceCents))
		}
		return nil
	case cmd == "add-customer" && len(rest) == 4:
		c, err := customers.New(rest[0], rest[1], rest[2], rest[3])
		if err != nil {
			return err
		}
		return s.Add(c)
	case (cmd == "preview" || cmd == "invoice") && len(rest) == 1:
		return bill(s, out, rest[0], cmd == "invoice")
	case cmd == "change-plan" && len(rest) == 3:
		c, err := s.Customer(rest[0])
		if err != nil {
			return err
		}
		c, err = c.ChangePlan(rest[1], rest[2])
		if err != nil {
			return err
		}
		return s.Update(c)
	case cmd == "statement" && len(rest) == 1:
		return statement(s, out, rest[0])
	}
	return errUsage
}

func bill(s *store.Store, out io.Writer, id string, issue bool) error {
	c, err := s.Customer(id)
	if err != nil {
		return err
	}
	inv, after, err := invoices.Next(c)
	if err != nil {
		return err
	}
	if issue {
		if err := s.Issue(after, inv); err != nil {
			return err
		}
	}
	invoices.Write(out, inv)
	return nil
}

func statement(s *store.Store, out io.Writer, id string) error {
	if _, err := s.Customer(id); err != nil {
		return err
	}
	sum := 0
	for _, inv := range s.Invoices(id) {
		fmt.Fprintf(out, "%s %s\n", inv.Date, money.Format(inv.TotalCents))
		sum += inv.TotalCents
	}
	fmt.Fprintf(out, "Sum: %s\n", money.Format(sum))
	return nil
}
