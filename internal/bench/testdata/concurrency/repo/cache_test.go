package cache

import "testing"

func TestGet(t *testing.T) {
	c := New()
	for range 2 {
		if v, err := c.Get("a", func(k string) (string, error) { return k + "!", nil }); err != nil || v != "a!" {
			t.Fatalf("got %q, %v", v, err)
		}
	}
}
