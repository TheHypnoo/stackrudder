package retry

import (
	"testing"
	"time"
)

func TestBackoffGrows(t *testing.T) {
	if Backoff(3, time.Second) <= Backoff(2, time.Second) {
		t.Fatal("backoff must grow")
	}
}
