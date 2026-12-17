package billing

import "math"

// Cents converts a decimal amount to the nearest cent.
func Cents(amount float64) int64 {
	return int64(math.Round(amount * 100))
}

// Invoice returns the amount to charge in cents.
func Invoice(amount float64) int64 {
	return Cents(amount)
}

// Refund returns the amount to give back in cents.
func Refund(amount, fee float64) int64 {
	return Cents(amount) - Cents(fee)
}
