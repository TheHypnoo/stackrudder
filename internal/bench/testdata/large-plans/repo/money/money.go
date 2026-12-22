// Package money formats amounts kept in integer cents.
package money

import "fmt"

// Format writes cents as units with two decimals.
func Format(cents int) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}
