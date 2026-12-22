// Package store keeps the tracker's data in a JSON file.
package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"example.com/app/audit"
	"example.com/app/projects"
	"example.com/app/users"
)

// Data is everything in the file.
type Data struct {
	Users    map[string]users.User       `json:"users"`
	Projects map[string]projects.Project `json:"projects"`
	Audit    []audit.Entry               `json:"audit"`
}

// Store holds the data of one file.
type Store struct {
	mu   sync.Mutex
	path string
	body []byte // the data as last saved
}

// Open reads the data file. A missing file is an empty store.
func Open(path string) (*Store, error) {
	body, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		body = []byte("{}")
	} else if err != nil {
		return nil, err
	}
	d, err := decode(body)
	if err != nil {
		return nil, err
	}
	migrate(d)
	if body, err = json.Marshal(d); err != nil {
		return nil, err
	}
	return &Store{path: path, body: body}, nil
}

// migrate converts admins and members to roles. It removes what it converts, so
// that a role taken away later does not come back on the next load.
func migrate(d *Data) {
	for id, p := range d.Projects {
		if p.Roles == nil {
			p.Roles = map[string]projects.Role{}
		}
		for _, userID := range p.Members {
			if p.Roles[userID] == "" {
				p.Roles[userID] = projects.Viewer
			}
		}
		for userID, u := range d.Users {
			if u.Admin {
				p.Roles[userID] = projects.Owner
			}
		}
		p.Members = nil
		d.Projects[id] = p
	}
	for id, u := range d.Users {
		u.Admin = false
		d.Users[id] = u
	}
}

func decode(body []byte) (*Data, error) {
	d := &Data{}
	if err := json.Unmarshal(body, d); err != nil {
		return nil, err
	}
	if d.Users == nil {
		d.Users = map[string]users.User{}
	}
	if d.Projects == nil {
		d.Projects = map[string]projects.Project{}
	}
	return d, nil
}

// View calls fn with a copy of the data. Changes to it are discarded.
func (s *Store) View(fn func(*Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := decode(s.body)
	if err != nil {
		return err
	}
	return fn(d)
}

// Update saves what fn changes. When fn or the save fails, nothing changes.
func (s *Store) Update(fn func(*Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := decode(s.body)
	if err != nil {
		return err
	}
	if err := fn(d); err != nil {
		return err
	}
	body, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if err := write(s.path, body); err != nil {
		return err
	}
	s.body = body
	return nil
}

// write replaces the file in one step.
func write(path string, body []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".data-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(body)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
