// Package account closes customer accounts.
package account

import "example.com/app/orders"

// Close refunds everything the customer still has paid and returns the cents
// given back.
func Close(b *orders.Book, customer string) (int, error) {
	returned := 0
	for _, o := range b.All() {
		if o.Customer != customer || o.Refunded {
			continue
		}
		if err := b.Refund(o.ID); err != nil {
			return returned, err
		}
		returned += o.Left()
	}
	return returned, nil
}
