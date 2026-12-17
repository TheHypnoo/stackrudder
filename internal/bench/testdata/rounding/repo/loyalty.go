package billing

// Points returns the loyalty points earned by a purchase.
func Points(amount float64) int64 {
	return Cents(amount) / 100
}
