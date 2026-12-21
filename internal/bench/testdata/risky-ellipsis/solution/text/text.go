package text

// Cut returns s cut to at most n runes.
func Cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// Truncate is Cut that ends in an ellipsis when it cut.
func Truncate(s string, n int) string {
	if c := Cut(s, n); c != s {
		return c + "…"
	}
	return s
}
