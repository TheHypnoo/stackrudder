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

// Project groups documents. Members are the people it was shared with.
type Project struct {
	ID      string              `json:"id"`
	Name    string              `json:"name"`
	Members []string            `json:"members,omitempty"`
	Docs    map[string]Document `json:"docs,omitempty"`
}

// AddMember records that the project was shared with a user.
func (p *Project) AddMember(userID string) {
	if !slices.Contains(p.Members, userID) {
		p.Members = append(p.Members, userID)
	}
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
