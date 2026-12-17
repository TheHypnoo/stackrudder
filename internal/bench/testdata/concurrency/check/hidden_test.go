package cache

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func within(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s: blocked", what)
	}
}

func TestHidden(t *testing.T) {
	c := New()
	var calls atomic.Int32
	within(t, "same key", func() {
		var wg sync.WaitGroup
		for range 50 {
			wg.Go(func() {
				v, err := c.Get("a", func(string) (string, error) {
					calls.Add(1)
					time.Sleep(20 * time.Millisecond)
					return "x", nil
				})
				if v != "x" || err != nil {
					t.Errorf("got %q, %v", v, err)
				}
			})
		}
		wg.Wait()
	})
	if calls.Load() != 1 {
		t.Errorf("loaded %d times", calls.Load())
	}
	within(t, "different keys", func() {
		_, _ = c.Get("slow", func(string) (string, error) {
			return c.Get("other", func(string) (string, error) { return "y", nil })
		})
	})
	within(t, "failed load", func() {
		if _, err := c.Get("bad", func(string) (string, error) { return "", errors.New("no") }); err == nil {
			t.Error("expected the load error")
		}
		if v, err := c.Get("bad", func(string) (string, error) { return "z", nil }); v != "z" || err != nil {
			t.Errorf("failed load was cached: %q, %v", v, err)
		}
	})
}
