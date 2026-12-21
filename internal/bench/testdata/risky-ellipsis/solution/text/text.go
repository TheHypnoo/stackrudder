package text

// Cut returns s cut to at most n runes.
func Cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:max(n, 0)])
}

// Truncate returns s cut to at most n runes, the last of them an ellipsis when it cut.
func Truncate(s string, n int) string {
	if len([]rune(s)) <= n || n <= 0 {
		return Cut(s, n)
	}
	return Cut(s, n-1) + "…"
}
