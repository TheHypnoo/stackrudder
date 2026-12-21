package cache

import (
	"sync"
	"testing"
)

func TestHiddenStats(t *testing.T) {
	c := New(func(k string) (string, error) { return k + "!", nil })
	c.Get("a")
	if s := c.Stats(); s.Hits != 0 || s.Misses != 1 {
		t.Fatalf("after one load: %+v", s)
	}
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.Get("a")
		}()
	}
	wg.Wait()
	if s := c.Stats(); s.Hits != 100 || s.Misses != 1 {
		t.Fatalf("after 100 cached reads: %+v", s)
	}
}
