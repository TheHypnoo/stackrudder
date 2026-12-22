// Package audit records who did what.
package audit

import "time"

// Entry is one operation.
type Entry struct {
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	Target string    `json:"target"`
	Denied bool      `json:"denied,omitempty"`
}

// Append returns the log with the entry, stamped with the current time.
func Append(log []Entry, e Entry) []Entry {
	e.At = time.Now().UTC()
	return append(log, e)
}
