package cache

import "sync"

type Cache struct {
	mu    sync.RWMutex
	items map[string]string
	load  func(key string) (string, error)
}

func New(load func(key string) (string, error)) *Cache {
	return &Cache{items: map[string]string{}, load: load}
}

func (c *Cache) Get(key string) (string, error) {
	c.mu.RLock()
	v, ok := c.items[key]
	c.mu.RUnlock()
	if ok {
		return v, nil
	}
	v, err := c.load(key)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	c.items[key] = v
	c.mu.Unlock()
	return v, nil
}
