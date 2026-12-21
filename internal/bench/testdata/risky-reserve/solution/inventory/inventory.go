package inventory

import (
	"errors"
	"sync"
)

var ErrShort = errors.New("inventory: not enough stock")

type Stock struct {
	mu  sync.Mutex
	qty map[string]int
}

func New(qty map[string]int) *Stock { return &Stock{qty: qty} }

// Reserve takes up to qty units of sku and returns how many it took.
func (s *Stock) Reserve(sku string, qty int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := min(qty, s.qty[sku])
	if n == 0 && qty > 0 {
		return 0, ErrShort
	}
	s.qty[sku] -= n
	return n, nil
}

// ReserveExactly takes qty units of sku, or none at all, under one lock, so that an order
// never holds stock it then gives back while other orders are turned away.
func (s *Stock) ReserveExactly(sku string, qty int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.qty[sku] < qty {
		return ErrShort
	}
	s.qty[sku] -= qty
	return nil
}

func (s *Stock) Release(sku string, qty int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.qty[sku] += qty
}

func (s *Stock) Available(sku string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.qty[sku]
}
