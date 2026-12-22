// Package users describes the people who use the tracker.
package users

// User is one account. An admin may change and remove anything.
type User struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Admin bool   `json:"admin,omitempty"`
}
