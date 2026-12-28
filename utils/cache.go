package utils

import (
	"sync"

	"github.com/hashicorp/golang-lru/v2/expirable"
)

// LoadCache shares concurrent misses without retaining failures.
type LoadCache[T any] struct {
	*expirable.LRU[string, T]
	pending sync.Map
}

func (c *LoadCache[T]) Load(id string, fetch func(string) (T, error)) (T, error) {
	if v, ok := c.Get(id); ok {
		return v, nil
	}
	job, _ := c.pending.LoadOrStore(id, sync.OnceValues(func() (T, error) {
		defer c.pending.Delete(id)
		if v, ok := c.Get(id); ok {
			return v, nil
		}
		return fetch(id)
	}))
	return job.(func() (T, error))()
}
