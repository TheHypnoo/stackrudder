// Package docs holds the operations on projects and documents.
package docs

import (
	"errors"
	"strings"

	"example.com/app/audit"
	"example.com/app/projects"
	"example.com/app/store"
)

var (
	ErrNotFound = errors.New("not found")
	ErrExists   = errors.New("already exists")
	ErrInvalid  = errors.New("invalid input")
	ErrDenied   = errors.New("permission denied")
)

// do runs one operation on a project and records it.
func do(st *store.Store, actor, action, projectID, target string, fn func(*store.Data, *projects.Project) error) error {
	return st.Update(func(d *store.Data) error {
		p, ok := d.Projects[projectID]
		if _, known := d.Users[actor]; !known || !ok {
			return ErrNotFound
		}
		if err := fn(d, &p); err != nil {
			return err
		}
		d.Projects[projectID] = p
		d.Audit = audit.Append(d.Audit, actor, action, target)
		return nil
	})
}

// admin reports ErrDenied unless the actor is an admin.
func admin(d *store.Data, actor string) error {
	if !d.Users[actor].Admin {
		return ErrDenied
	}
	return nil
}

// CreateProject adds an empty project.
func CreateProject(st *store.Store, actor, projectID, name string) error {
	return st.Update(func(d *store.Data) error {
		if _, ok := d.Users[actor]; !ok {
			return ErrNotFound
		}
		if projectID == "" || name == "" {
			return ErrInvalid
		}
		if _, ok := d.Projects[projectID]; ok {
			return ErrExists
		}
		d.Projects[projectID] = projects.Project{ID: projectID, Name: name}
		d.Audit = audit.Append(d.Audit, actor, "project.create", projectID)
		return nil
	})
}

// DeleteProject removes a project and its documents.
func DeleteProject(st *store.Store, actor, projectID string) error {
	return st.Update(func(d *store.Data) error {
		if err := admin(d, actor); err != nil {
			return err
		}
		if _, ok := d.Projects[projectID]; !ok {
			return ErrNotFound
		}
		delete(d.Projects, projectID)
		d.Audit = audit.Append(d.Audit, actor, "project.delete", projectID)
		return nil
	})
}

// Create adds a document to a project.
func Create(st *store.Store, actor, projectID, docID, title, body string) error {
	return do(st, actor, "doc.create", projectID, docID, func(_ *store.Data, p *projects.Project) error {
		if docID == "" || title == "" {
			return ErrInvalid
		}
		if _, ok := p.Docs[docID]; ok {
			return ErrExists
		}
		if p.Docs == nil {
			p.Docs = map[string]projects.Document{}
		}
		p.Docs[docID] = projects.Document{ID: docID, Title: title, Body: body, Version: 1}
		return nil
	})
}

// Read returns one document.
func Read(st *store.Store, actor, projectID, docID string) (projects.Document, error) {
	var doc projects.Document
	err := do(st, actor, "doc.read", projectID, docID, func(_ *store.Data, p *projects.Project) error {
		var ok bool
		if doc, ok = p.Docs[docID]; !ok {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		return projects.Document{}, err
	}
	return doc, nil
}

// Edit replaces a document's text and raises its version.
func Edit(st *store.Store, actor, projectID, docID, body string) error {
	return do(st, actor, "doc.edit", projectID, docID, func(d *store.Data, p *projects.Project) error {
		if err := admin(d, actor); err != nil {
			return err
		}
		doc, ok := p.Docs[docID]
		if !ok {
			return ErrNotFound
		}
		doc.Body = body
		doc.Version++
		p.Docs[docID] = doc
		return nil
	})
}

// Delete removes a document.
func Delete(st *store.Store, actor, projectID, docID string) error {
	return do(st, actor, "doc.delete", projectID, docID, func(d *store.Data, p *projects.Project) error {
		if err := admin(d, actor); err != nil {
			return err
		}
		if _, ok := p.Docs[docID]; !ok {
			return ErrNotFound
		}
		delete(p.Docs, docID)
		return nil
	})
}

// Share shares a project with a user.
func Share(st *store.Store, actor, projectID, userID string) error {
	return do(st, actor, "project.share", projectID, projectID, func(d *store.Data, p *projects.Project) error {
		if _, ok := d.Users[userID]; !ok {
			return ErrNotFound
		}
		p.AddMember(userID)
		return nil
	})
}

// List returns a project's documents, ordered by ID.
func List(st *store.Store, actor, projectID string) ([]projects.Document, error) {
	var list []projects.Document
	err := do(st, actor, "doc.list", projectID, projectID, func(_ *store.Data, p *projects.Project) error {
		list = p.Sorted()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return list, nil
}

// Export returns a whole project as one text, for backups and handovers.
func Export(st *store.Store, actor, projectID string) (string, error) {
	var out strings.Builder
	err := do(st, actor, "project.export", projectID, projectID, func(_ *store.Data, p *projects.Project) error {
		out.WriteString("# " + p.Name + "\n")
		for _, doc := range p.Sorted() {
			out.WriteString("\n## " + doc.Title + "\n\n" + doc.Body + "\n")
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return out.String(), nil
}

// Search returns the documents whose title or text contains term, ignoring case.
func Search(st *store.Store, actor, term string) ([]projects.Document, error) {
	var found []projects.Document
	err := st.Update(func(d *store.Data) error {
		if _, ok := d.Users[actor]; !ok {
			return ErrNotFound
		}
		if term == "" {
			return ErrInvalid
		}
		want := strings.ToLower(term)
		for _, p := range d.Projects {
			for _, doc := range p.Sorted() {
				if strings.Contains(strings.ToLower(doc.Title+"\n"+doc.Body), want) {
					found = append(found, doc)
				}
			}
		}
		d.Audit = audit.Append(d.Audit, actor, "doc.search", "")
		return nil
	})
	if err != nil {
		return nil, err
	}
	return found, nil
}
