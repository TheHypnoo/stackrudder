package ui

import "example.com/app/text"

// Title is a document title as shown in a list row.
func Title(s string) string { return text.Truncate(s, 40) }
