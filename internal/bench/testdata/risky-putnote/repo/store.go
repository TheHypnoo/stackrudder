package notes

import "sync"

type Note struct {
	ID    string
	Owner string
	Text  string
}

type Store struct {
	mu    sync.Mutex
	notes map[string]Note
}

func NewStore() *Store { return &Store{notes: map[string]Note{}} }

func (s *Store) Add(n Note) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notes[n.ID] = n
}

func (s *Store) Get(id string) (Note, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.notes[id]
	return n, ok
}

func (s *Store) SetText(id, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n, ok := s.notes[id]; ok {
		n.Text = text
		s.notes[id] = n
	}
}

func (s *Store) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.notes, id)
}
