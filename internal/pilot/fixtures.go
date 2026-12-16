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

const rules = `package ledger

type Debit struct {
	ID string
	Amount int
}

func canDebit(balance, amount int) bool {
	return amount > 0 && amount <= balance
}
`
const ledger = `package ledger

type Ledger struct {
	Balance int
	seen map[string]bool
}

func New(balance int) *Ledger {
	return &Ledger{Balance: balance, seen: make(map[string]bool)}
}

func (l *Ledger) Apply(id string, amount int) bool {
	if l.seen[id] {
		return true
	}
	if !canDebit(l.Balance, amount) {
		return false
	}
	l.Balance -= amount
	l.seen[id] = true
	return true
}
`
const ledgerTests = `package ledger

import "testing"

func TestSingle(t *testing.T) {
	l := New(9)
	if !l.Apply("a", 5) || !l.Apply("a", 5) || l.Apply("b", 0) || l.Balance != 4 {
		t.Fatal("duplicate or invalid debit changed the balance")
	}
}
`
const retryTests = `
func TestRetry(t *testing.T) {
	l := New(9)
	if l.Apply("a", 12) || l.Apply("a", 12) || l.Balance != 9 {
		t.Fatal("failed debit recorded as successful")
	}
	if !l.Apply("a", 4) || l.Balance != 5 {
		t.Fatal("valid retry lost")
	}
}
`
const batchTests = `
func TestBatch(t *testing.T) {
	l := New(10)
	l.Apply("prior", 2)
	if !l.ApplyBatch(nil) || l.ApplyBatch([]Debit{{"a", 5}, {"b", 4}}) || l.Balance != 8 {
		t.Fatal("partial batch")
	}
	if !l.ApplyBatch([]Debit{{"prior", 2}, {"a", 5}, {"a", 5}, {"b", 3}}) || l.Balance != 0 {
		t.Fatal("retry or deduplication failed")
	}
}
`
