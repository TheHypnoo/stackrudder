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

// Append returns the log with one more entry.
func Append(log []Entry, actor, action, target string) []Entry {
	return append(log, Entry{At: time.Now().UTC(), Actor: actor, Action: action, Target: target})
}
