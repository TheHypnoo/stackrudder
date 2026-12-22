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
