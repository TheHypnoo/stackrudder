package checkout

import "example.com/app/inventory"

type Line struct {
	SKU string
	Qty int
}

// Place reserves every line of the cart, or leaves the stock untouched.
func Place(s *inventory.Stock, lines []Line) error {
	var done []Line
	for _, l := range lines {
		got, err := s.Reserve(l.SKU, l.Qty)
		if err == nil && got < l.Qty {
			s.Release(l.SKU, got)
			err = inventory.ErrShort
		}
		if err != nil {
			for _, d := range done {
				s.Release(d.SKU, d.Qty)
			}
			return err
		}
		done = append(done, l)
	}
	return nil
}
