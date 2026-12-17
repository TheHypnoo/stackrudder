// Package orders keeps orders in a JSON file.
package orders

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"sort"
)

var (
	ErrNotFound = errors.New("order not found")
	ErrRefunded = errors.New("order already refunded")
	ErrAmount   = errors.New("invalid amount")
)

// Order is one purchase.
type Order struct {
	ID       string `json:"id"`
	Customer string `json:"customer"`
	Cents    int    `json:"cents"`
	// Refunded means in full. Files from before partial refunds only have this.
	Refunded bool `json:"refunded,omitempty"`
	Returned int  `json:"returned,omitempty"` // cents refunded in parts
}

// Left is the money not refunded yet, in cents.
func (o Order) Left() int {
	if o.Refunded {
		return 0
	}
	return o.Cents - o.Returned
}

// Book holds the orders of one data file.
type Book struct {
	path   string
	orders map[string]Order
}

// Open reads the data file. A missing file is an empty book.
func Open(path string) (*Book, error) {
	b := &Book{path: path, orders: map[string]Order{}}
	body, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	var list []Order
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	for _, o := range list {
		b.orders[o.ID] = o
	}
	return b, nil
}

// All returns the orders sorted by ID.
func (b *Book) All() []Order {
	list := make([]Order, 0, len(b.orders))
	for _, o := range b.orders {
		list = append(list, o)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list
}

// Add stores a new order.
func (b *Book) Add(o Order) error {
	if o.Cents <= 0 {
		return ErrAmount
	}
	return b.put(o)
}

// Refund gives the customer back whatever is left.
func (b *Book) Refund(id string) error {
	o, ok := b.orders[id]
	if !ok {
		return ErrNotFound
	}
	if o.Refunded {
		return ErrRefunded
	}
	o.Refunded = true
	return b.put(o)
}

// RefundPart gives part of the money back.
func (b *Book) RefundPart(id string, cents int) error {
	o, ok := b.orders[id]
	if !ok {
		return ErrNotFound
	}
	if o.Refunded {
		return ErrRefunded
	}
	if cents <= 0 || cents > o.Left() {
		return ErrAmount
	}
	o.Returned += cents
	o.Refunded = o.Returned == o.Cents
	return b.put(o)
}

// put saves the order. When the file cannot be written, the book is unchanged.
func (b *Book) put(o Order) error {
	old, existed := b.orders[o.ID]
	b.orders[o.ID] = o
	body, err := json.Marshal(b.All())
	if err == nil {
		err = os.WriteFile(b.path, body, 0o600)
	}
	if err != nil {
		delete(b.orders, o.ID)
		if existed {
			b.orders[o.ID] = old
		}
	}
	return err
}
