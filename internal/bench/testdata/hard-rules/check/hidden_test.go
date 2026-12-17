package booking

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
)

func madrid(t *testing.T) *time.Location {
	t.Helper()
	l, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func show(slots []Slot) string {
	var out []string
	for _, s := range slots {
		out = append(out, s.Start.Format("02T15:04")+"-"+s.End.Format("02T15:04"))
	}
	return strings.Join(out, " ")
}

func TestHidden(t *testing.T) {
	l := madrid(t)
	at := func(month time.Month, day, hour, minute int) time.Time {
		return time.Date(2026, month, day, hour, minute, 0, 0, l)
	}
	// 2026-06-01 is a Monday.
	mon := Opening{time.Monday, "09:00", "12:00"}
	for name, c := range map[string]struct {
		venue    Venue
		from, to time.Time
		want     string
	}{
		"weekly":             {Venue{Openings: []Opening{mon}}, at(6, 1, 0, 0), at(6, 9, 0, 0), "01T09:00-01T12:00 08T09:00-08T12:00"},
		"until midnight":     {Venue{Openings: []Opening{{time.Monday, "20:00", "24:00"}}}, at(6, 1, 0, 0), at(6, 3, 0, 0), "01T20:00-02T00:00"},
		"overnight":          {Venue{Openings: []Opening{{time.Monday, "22:00", "02:00"}}}, at(6, 1, 0, 0), at(6, 3, 0, 0), "01T22:00-02T02:00"},
		"full day":           {Venue{Openings: []Opening{{time.Monday, "08:00", "08:00"}}}, at(6, 1, 0, 0), at(6, 3, 0, 0), "01T08:00-02T08:00"},
		"started before":     {Venue{Openings: []Opening{{time.Monday, "22:00", "04:00"}}}, at(6, 2, 1, 0), at(6, 2, 12, 0), "02T01:00-02T04:00"},
		"closed keeps night": {Venue{Openings: []Opening{{time.Monday, "22:00", "02:00"}, {time.Tuesday, "09:00", "10:00"}}, Closed: []string{"2026-06-02"}}, at(6, 1, 0, 0), at(6, 3, 0, 0), "01T22:00-02T02:00"},
		"closed start":       {Venue{Openings: []Opening{{time.Monday, "22:00", "02:00"}, {time.Tuesday, "09:00", "10:00"}}, Closed: []string{"2026-06-01"}}, at(6, 1, 0, 0), at(6, 3, 0, 0), "02T09:00-02T10:00"},
		"touching merge":     {Venue{Openings: []Opening{{time.Monday, "11:00", "13:00"}, {time.Monday, "09:00", "11:00"}}, Shortest: 4 * time.Hour}, at(6, 1, 0, 0), at(6, 2, 0, 0), "01T09:00-01T13:00"},
		"contained":          {Venue{Openings: []Opening{{time.Monday, "09:00", "18:00"}, {time.Monday, "10:00", "11:00"}}}, at(6, 1, 0, 0), at(6, 2, 0, 0), "01T09:00-01T18:00"},
		"cleaning after":     {Venue{Openings: []Opening{mon}, Cleaning: 15 * time.Minute, Booked: []Slot{{at(6, 1, 10, 0), at(6, 1, 11, 0)}}}, at(6, 1, 0, 0), at(6, 2, 0, 0), "01T09:00-01T10:00 01T11:15-01T12:00"},
		"cleaning from past": {Venue{Openings: []Opening{mon}, Cleaning: time.Hour, Booked: []Slot{{at(6, 1, 7, 0), at(6, 1, 8, 30)}}}, at(6, 1, 9, 0), at(6, 2, 0, 0), "01T09:30-01T12:00"},
		"unsorted bookings":  {Venue{Openings: []Opening{mon}, Booked: []Slot{{at(6, 1, 11, 0), at(6, 1, 11, 30)}, {at(6, 1, 9, 0), at(6, 1, 10, 30)}, {at(6, 1, 9, 30), at(6, 1, 10, 0)}}}, at(6, 1, 0, 0), at(6, 2, 0, 0), "01T10:30-01T11:00 01T11:30-01T12:00"},
		"clip then drop":     {Venue{Openings: []Opening{mon}, Shortest: time.Hour}, at(6, 1, 11, 30), at(6, 9, 0, 0), "08T09:00-08T12:00"},
		"exactly shortest":   {Venue{Openings: []Opening{mon}, Shortest: 3 * time.Hour}, at(6, 1, 0, 0), at(6, 2, 0, 0), "01T09:00-01T12:00"},
		"spring forward":     {Venue{Openings: []Opening{{time.Saturday, "22:00", "06:00"}}, Shortest: 7*time.Hour + time.Minute}, at(3, 28, 0, 0), at(3, 30, 0, 0), ""},
		"after the change":   {Venue{Openings: []Opening{{time.Sunday, "09:00", "10:00"}}}, at(3, 28, 0, 0), at(3, 30, 0, 0), "29T09:00-29T10:00"},
		"autumn":             {Venue{Openings: []Opening{{time.Monday, "09:00", "10:00"}}}, at(10, 24, 0, 0), at(10, 27, 0, 0), "26T09:00-26T10:00"},
		"none":               {Venue{}, at(6, 1, 0, 0), at(6, 2, 0, 0), ""},
		"empty range":        {Venue{Openings: []Opening{mon}}, at(6, 1, 10, 0), at(6, 1, 10, 0), ""},
	} {
		c.venue.Location = l
		before := fmt.Sprintf("%+v", c.venue)
		got, err := Free(c.venue, c.from.UTC(), c.to.UTC())
		if err != nil || got == nil || show(got) != c.want {
			t.Errorf("%s: got %q (nil %v, err %v), want %q", name, show(got), got == nil, err, c.want)
		}
		if fmt.Sprintf("%+v", c.venue) != before {
			t.Errorf("%s: the venue was modified", name)
		}
	}
	for _, bad := range []string{"9", "25:00", "12:60", "", "24:30", "ab:cd", "24:00"} {
		v := Venue{Location: l, Openings: []Opening{mon, {time.Monday, bad, "13:00"}}}
		if _, err := Free(v, at(6, 1, 0, 0), at(6, 2, 0, 0)); err == nil || !strings.Contains(err.Error(), "1") {
			t.Errorf("start %q: error %v", bad, err)
		}
	}
	v := Venue{Location: l, Booked: []Slot{{at(6, 1, 9, 0), at(6, 1, 9, 0)}}}
	if _, err := Free(v, at(6, 1, 0, 0), at(6, 2, 0, 0)); err == nil || !strings.Contains(err.Error(), "0") {
		t.Errorf("empty booking: error %v", err)
	}
	backing := slices.Clone([]Slot{{at(6, 1, 11, 0), at(6, 1, 12, 0)}, {at(6, 1, 9, 0), at(6, 1, 10, 0)}})
	if _, err := Free(Venue{Location: l, Booked: backing}, at(6, 1, 0, 0), at(6, 2, 0, 0)); err != nil || backing[0].Start.Hour() != 11 {
		t.Errorf("bookings were reordered, %v", err)
	}
}
