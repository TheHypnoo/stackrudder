package cache

// Cache keeps loaded values in memory. It is used from many goroutines.
type Cache struct {
	values map[string]string
}

// New returns an empty cache.
func New() *Cache {
	return &Cache{values: map[string]string{}}
}

// Get returns the cached value or loads it. A failed load is not cached, so the
// next call tries again.
func (c *Cache) Get(key string, load func(string) (string, error)) (string, error) {
	if v, ok := c.values[key]; ok {
		return v, nil
	}
	v, err := load(key)
	if err != nil {
		return "", err
	}
	c.values[key] = v
	return v, nil
}
