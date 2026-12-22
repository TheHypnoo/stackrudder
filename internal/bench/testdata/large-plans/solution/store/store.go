// Package store keeps customers and invoices in one JSON file.
package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"

	"example.com/app/customers"
	"example.com/app/invoices"
)

type data struct {
	Customers []customers.Customer `json:"customers"`
	Invoices  []invoices.Invoice   `json:"invoices"`
}

// Store is the content of one data file.
type Store struct {
	path string
	data data
}

// Open reads the data file. A missing file is an empty store.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	body, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(body, &s.data); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) index(id string) int {
	return slices.IndexFunc(s.data.Customers, func(c customers.Customer) bool { return c.ID == id })
}

// Customer returns the customer with the given ID.
func (s *Store) Customer(id string) (customers.Customer, error) {
	i := s.index(id)
	if i < 0 {
		return customers.Customer{}, customers.ErrNotFound
	}
	return s.data.Customers[i], nil
}

// Invoices returns a customer's invoices, oldest first.
func (s *Store) Invoices(customer string) []invoices.Invoice {
	var list []invoices.Invoice
	for _, i := range s.data.Invoices {
		if i.Customer == customer {
			list = append(list, i)
		}
	}
	return list
}

// Add saves a new customer.
func (s *Store) Add(c customers.Customer) error {
	if s.index(c.ID) >= 0 {
		return customers.ErrExists
	}
	next := s.data
	next.Customers = append(slices.Clone(next.Customers), c)
	return s.save(next)
}

// Update saves changes to an existing customer.
func (s *Store) Update(c customers.Customer) error {
	i := s.index(c.ID)
	if i < 0 {
		return customers.ErrNotFound
	}
	next := s.data
	next.Customers = slices.Clone(next.Customers)
	next.Customers[i] = c
	return s.save(next)
}

// Issue saves an invoice together with the customer it moved to a new cycle.
func (s *Store) Issue(c customers.Customer, inv invoices.Invoice) error {
	i := s.index(c.ID)
	if i < 0 {
		return customers.ErrNotFound
	}
	next := s.data
	next.Customers = slices.Clone(next.Customers)
	next.Customers[i] = c
	next.Invoices = append(slices.Clone(next.Invoices), inv)
	return s.save(next)
}

// save replaces the file. On failure the file and the store keep their content.
func (s *Store) save(next data) error {
	body, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, body, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	s.data = next
	return nil
}
