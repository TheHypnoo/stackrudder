package cache

import "sync"

type entry struct {
	mu     sync.Mutex
	loaded bool
	value  string
}

// Cache keeps loaded values in memory. It is used from many goroutines.
type Cache struct {
	mu      sync.Mutex
	entries map[string]*entry
}

// New returns an empty cache.
func New() *Cache {
	return &Cache{entries: map[string]*entry{}}
}

// Get returns the cached value or loads it. A failed load is not cached, so the
// next call tries again.
func (c *Cache) Get(key string, load func(string) (string, error)) (string, error) {
	c.mu.Lock()
	e := c.entries[key]
	if e == nil {
		e = &entry{}
		c.entries[key] = e
	}
	c.mu.Unlock()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.loaded {
		return e.value, nil
	}
	v, err := load(key)
	if err != nil {
		return "", err
	}
	e.value, e.loaded = v, true
	return v, nil
}
