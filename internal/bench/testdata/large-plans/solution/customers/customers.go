// Package customers describes who is subscribed to what.
package customers

import (
	"errors"
	"time"

	"example.com/app/plans"
)

var (
	ErrNotFound = errors.New("customer not found")
	ErrExists   = errors.New("customer already exists")
	ErrDate     = errors.New("invalid date")
)

// Customer is one subscription.
type Customer struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Plan       string `json:"plan"`
	CycleStart string `json:"cycle_start"` // first day of the current cycle
	// BalanceCents goes to the next invoices: owed if positive, credit if negative.
	BalanceCents int `json:"balance_cents,omitempty"`
}

// New checks the plan and the start date.
func New(id, name, plan, start string) (Customer, error) {
	if _, err := plans.Get(plan); err != nil {
		return Customer{}, err
	}
	day, err := ParseDate(start)
	if err != nil || day.Day() > 28 {
		return Customer{}, ErrDate
	}
	return Customer{ID: id, Name: name, Plan: plan, CycleStart: start}, nil
}

// ParseDate reads a YYYY-MM-DD date.
func ParseDate(s string) (time.Time, error) {
	day, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return time.Time{}, ErrDate
	}
	return day, nil
}

// Cycle returns the first day of the current cycle and of the one after it.
func (c Customer) Cycle() (start, next time.Time, err error) {
	start, err = ParseDate(c.CycleStart)
	if err != nil {
		return start, next, err
	}
	return start, start.AddDate(0, 1, 0), nil
}

// ChangePlan moves the customer to another plan on a date of the current cycle.
// The difference for the days left, that date included, goes to the balance.
func (c Customer) ChangePlan(plan, date string) (Customer, error) {
	from, err := plans.Get(c.Plan)
	if err != nil {
		return c, err
	}
	to, err := plans.Get(plan)
	if err != nil {
		return c, err
	}
	start, next, err := c.Cycle()
	if err != nil {
		return c, err
	}
	day, err := ParseDate(date)
	if err != nil || day.Before(start) || !day.Before(next) {
		return c, ErrDate
	}
	c.BalanceCents += prorate(to.PriceCents-from.PriceCents, days(day, next), days(start, next))
	c.Plan = plan
	return c, nil
}

func days(from, to time.Time) int { return int(to.Sub(from) / (24 * time.Hour)) }

// prorate returns cents*part/whole, rounding the size of the line half up.
func prorate(cents, part, whole int) int {
	if cents < 0 {
		return -prorate(-cents, part, whole)
	}
	return (2*cents*part + whole) / (2 * whole)
}
