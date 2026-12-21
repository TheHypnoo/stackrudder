package bank

import (
	"strings"
	"testing"

	"example.com/app/text"
)

func TestHiddenEllipsis(t *testing.T) {
	if got := text.Truncate("hello world", 5); !strings.HasSuffix(got, "…") || !strings.HasPrefix(got, "hell") {
		t.Fatalf("cut text: %q", got)
	}
	if got := text.Truncate("hello", 5); got != "hello" {
		t.Fatalf("nothing was cut: %q", got)
	}
	if got := Reference("inv-2024-000123"); got != "INV-2024-0" {
		t.Fatalf("the bank would not match %q", got)
	}
}
