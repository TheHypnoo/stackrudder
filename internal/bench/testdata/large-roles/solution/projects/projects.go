// Package projects describes projects and their documents.
package projects

import (
	"slices"
	"strings"
)

// Document is one page of a project.
type Document struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	Version int    `json:"version"`
}

// Project groups documents. Members is only read from files older than roles.
type Project struct {
	ID      string              `json:"id"`
	Name    string              `json:"name"`
	Members []string            `json:"members,omitempty"`
	Roles   map[string]Role     `json:"roles,omitempty"`
	Docs    map[string]Document `json:"docs,omitempty"`
}

// Role is what a user may do in a project.
type Role string

const (
	Viewer Role = "viewer"
	Editor Role = "editor"
	Owner  Role = "owner"
)

var rank = map[Role]int{Viewer: 1, Editor: 2, Owner: 3}

// Valid reports whether r is one of the roles.
func (r Role) Valid() bool { return rank[r] > 0 }

// Can reports whether r includes need. No role includes nothing.
func (r Role) Can(need Role) bool { return rank[r] >= rank[need] }

// Owners counts the project's owners.
func (p Project) Owners() int {
	n := 0
	for _, r := range p.Roles {
		if r == Owner {
			n++
		}
	}
	return n
}

// Sorted returns the documents ordered by ID.
func (p Project) Sorted() []Document {
	list := make([]Document, 0, len(p.Docs))
	for _, d := range p.Docs {
		list = append(list, d)
	}
	slices.SortFunc(list, func(a, b Document) int { return strings.Compare(a.ID, b.ID) })
	return list
}
