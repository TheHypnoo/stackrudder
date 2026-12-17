// Package loyalty rewards customers for what they spend.
package loyalty

import "example.com/app/orders"

// Points gives one point for every full euro an order is worth, order by order.
// Refunded money earns nothing.
func Points(b *orders.Book, customer string) int {
	points := 0
	for _, o := range b.All() {
		if o.Customer == customer && !o.Refunded {
			points += o.Cents / 100
		}
	}
	return points
}
