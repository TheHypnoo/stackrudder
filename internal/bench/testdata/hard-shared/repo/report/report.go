// Package report summarizes a book for accounting.
package report

import (
	"fmt"
	"strings"

	"example.com/app/orders"
)

// Revenue is the money kept after refunds, in cents.
func Revenue(b *orders.Book) int {
	total := 0
	for _, o := range b.All() {
		if !o.Refunded {
			total += o.Cents
		}
	}
	return total
}

// CSV lists every order with the cents paid and the cents refunded.
func CSV(b *orders.Book) string {
	var s strings.Builder
	s.WriteString("id,paid,refunded\n")
	for _, o := range b.All() {
		refunded := 0
		if o.Refunded {
			refunded = o.Cents
		}
		fmt.Fprintf(&s, "%s,%d,%d\n", o.ID, o.Cents, refunded)
	}
	return s.String()
}
