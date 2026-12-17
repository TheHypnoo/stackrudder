package billing

import "testing"

func TestWholeAmounts(t *testing.T) {
	if Invoice(20) != 2000 || Refund(20, 1) != 1900 || Points(20) != 20 {
		t.Fatal("whole amounts changed")
	}
}
