package bank

import (
	"strings"

	"example.com/app/text"
)

// Reference is the key the bank matches a payment on.
func Reference(invoice string) string {
	return text.Cut(strings.ToUpper(invoice), 10)
}
