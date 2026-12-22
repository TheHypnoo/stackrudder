// Package plans is the plan catalog.
package plans

import (
	"errors"
	"slices"
)

// ErrUnknown is returned for a plan that is not in the catalog.
var ErrUnknown = errors.New("unknown plan")

// Plan is one subscription level.
type Plan struct {
	ID         string
	Name       string
	PriceCents int // per month
}

var catalog = []Plan{
	{ID: "basic", Name: "Basic", PriceCents: 900},
	{ID: "pro", Name: "Pro", PriceCents: 2900},
	{ID: "team", Name: "Team", PriceCents: 9900},
}

// All returns the plans, cheapest first.
func All() []Plan { return slices.Clone(catalog) }

// Get returns the plan with the given ID.
func Get(id string) (Plan, error) {
	for _, p := range catalog {
		if p.ID == id {
			return p, nil
		}
	}
	return Plan{}, ErrUnknown
}
