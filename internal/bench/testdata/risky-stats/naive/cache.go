package cache

import "sync"

type Cache struct {
	mu    sync.RWMutex
	items map[string]string
	load  func(key string) (string, error)

	hits, misses int
}

type Stats struct{ Hits, Misses int }

func New(load func(key string) (string, error)) *Cache {
	return &Cache{items: map[string]string{}, load: load}
}

func (c *Cache) Stats() Stats { return Stats{c.hits, c.misses} }

func (c *Cache) Get(key string) (string, error) {
	c.mu.RLock()
	v, ok := c.items[key]
	c.mu.RUnlock()
	if ok {
		c.hits++
		return v, nil
	}
	c.misses++
	v, err := c.load(key)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	c.items[key] = v
	c.mu.Unlock()
	return v, nil
}
