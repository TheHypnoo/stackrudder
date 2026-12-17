package retry

import "time"

// Backoff returns how long to wait before the given attempt. Attempts start at 1.
func Backoff(attempt int, base time.Duration) time.Duration {
	return time.Duration(attempt-1) * base
}
