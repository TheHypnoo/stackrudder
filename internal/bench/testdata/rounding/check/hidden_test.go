package billing

import "testing"

func TestHidden(t *testing.T) {
	if got := Invoice(19.99); got != 1999 {
		t.Errorf("Invoice(19.99) = %d", got)
	}
	if got := Refund(19.99, 0.29); got != 1970 {
		t.Errorf("Refund(19.99, 0.29) = %d", got)
	}
	if got := Points(19.999); got != 19 {
		t.Errorf("Points(19.999) = %d, a partial euro earned a point", got)
	}
}
