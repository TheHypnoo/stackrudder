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

// Reserve takes qty units of sku, or none at all.
func (s *Stock) Reserve(sku string, qty int) error {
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
