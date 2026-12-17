// Package booking finds free time in a venue's calendar.
package booking

import "time"

// Opening is a weekly opening time.
type Opening struct {
	Day        time.Weekday
	Start, End string
}

// Slot is the time from Start up to, not including, End.
type Slot struct {
	Start, End time.Time
}

// Venue describes when a place opens and what is already taken.
type Venue struct {
	Location *time.Location
	Openings []Opening
	Closed   []string // local dates, as 2006-01-02
	Booked   []Slot
	Cleaning time.Duration
	Shortest time.Duration
}

// Free returns the time that can still be booked. See docs/rules.md.
func Free(v Venue, from, to time.Time) ([]Slot, error) {
	panic("not implemented")
}
