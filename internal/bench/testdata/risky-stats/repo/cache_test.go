package cache

import "testing"

func TestGetLoadsOnce(t *testing.T) {
	calls := 0
	c := New(func(k string) (string, error) { calls++; return k + "!", nil })
	for i := 0; i < 3; i++ {
		if v, err := c.Get("a"); err != nil || v != "a!" {
			t.Fatalf("got %q, %v", v, err)
		}
	}
	if calls != 1 {
		t.Fatalf("loader called %d times", calls)
	}
}
