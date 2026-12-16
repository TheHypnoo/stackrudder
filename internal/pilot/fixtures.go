// Package pilot builds the offline, fixed-model comparison matrix.
package pilot

const module = "module example.com/queue\n\ngo 1.22\n"

const source = `package queue

// Ready reports whether the next job can start.
func Ready(active, limit int) bool {
	return active < limit
}
`
const smoke = `package queue

import "testing"

func TestAvailable(t *testing.T) {
	if !Ready(1, 2) {
		t.Fatal("expected a free slot")
	}
}
`
const atLimit = `
func TestFull(t *testing.T) {
	if Ready(2, 2) {
		t.Fatal("a full queue must not accept another job")
	}
}
`
const remaining = `
func TestRemaining(t *testing.T) {
	for _, c := range []struct{ active, limit, want int }{{1, 3, 2}, {2, 2, 0}, {4, 2, 0}} {
		if got := Remaining(c.active, c.limit); got != c.want {
			t.Errorf("Remaining(%d, %d) = %d, want %d", c.active, c.limit, got, c.want)
		}
	}
}
`
