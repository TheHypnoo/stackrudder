// Package booking finds free time in a venue's calendar.
package booking

import (
	"fmt"
	"slices"
	"time"
)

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

func clock(s string, end bool) (int, error) {
	if end && s == "24:00" {
		return 24 * 60, nil
	}
	t, err := time.Parse("15:04", s)
	if err != nil || len(s) != 5 {
		return 0, fmt.Errorf("invalid time %q", s)
	}
	return t.Hour()*60 + t.Minute(), nil
}

func byStart(a, b Slot) int { return a.Start.Compare(b.Start) }

// Free returns the time that can still be booked. See docs/rules.md.
func Free(v Venue, from, to time.Time) ([]Slot, error) {
	var open []Slot
	from, to = from.In(v.Location), to.In(v.Location)
	for i, o := range v.Openings {
		start, err := clock(o.Start, false)
		if err != nil {
			return nil, fmt.Errorf("opening %d: %w", i, err)
		}
		end, err := clock(o.End, true)
		if err != nil {
			return nil, fmt.Errorf("opening %d: %w", i, err)
		}
		if end <= start {
			end += 24 * 60
		}
		// An opening can have started up to one day before from.
		for day := time.Date(from.Year(), from.Month(), from.Day()-1, 12, 0, 0, 0, v.Location); ; day = day.AddDate(0, 0, 1) {
			at := func(minutes int) time.Time {
				return time.Date(day.Year(), day.Month(), day.Day(), 0, minutes, 0, 0, v.Location)
			}
			if !at(0).Before(to) {
				break
			}
			if day.Weekday() == o.Day && !slices.Contains(v.Closed, day.Format(time.DateOnly)) {
				open = append(open, Slot{at(start), at(end)})
			}
		}
	}
	booked := slices.Clone(v.Booked)
	for i, b := range booked {
		if !b.End.After(b.Start) {
			return nil, fmt.Errorf("booking %d does not end after it starts", i)
		}
		booked[i].End = b.End.Add(v.Cleaning)
	}
	slices.SortFunc(open, byStart)
	slices.SortFunc(booked, byStart)
	var merged []Slot
	for _, s := range open {
		if n := len(merged); n > 0 && !s.Start.After(merged[n-1].End) {
			if s.End.After(merged[n-1].End) {
				merged[n-1].End = s.End
			}
			continue
		}
		merged = append(merged, s)
	}
	free := []Slot{}
	add := func(start, end time.Time) {
		if end.After(start) && end.Sub(start) >= v.Shortest {
			free = append(free, Slot{start.In(v.Location), end.In(v.Location)})
		}
	}
	for _, s := range merged {
		if s.Start.Before(from) {
			s.Start = from
		}
		if s.End.After(to) {
			s.End = to
		}
		for _, b := range booked {
			if !b.End.After(s.Start) || !b.Start.Before(s.End) {
				continue
			}
			add(s.Start, b.Start)
			s.Start = b.End
		}
		add(s.Start, s.End)
	}
	return free, nil
}
