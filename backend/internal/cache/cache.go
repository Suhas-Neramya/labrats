// Package cache is a small bounded, concurrency-safe TTL cache. It has no
// background goroutine and never serves an expired value.
package cache

import (
	"sync"
	"time"
)

type entry[V any] struct {
	value   V
	expires time.Time
}

type TTL[V any] struct {
	mu  sync.Mutex
	ttl time.Duration
	max int
	m   map[string]entry[V]
}

func New[V any](ttl time.Duration, max int) *TTL[V] {
	return &TTL[V]{ttl: ttl, max: max, m: make(map[string]entry[V])}
}

func (c *TTL[V]) Get(key string) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.m[key]
	if !ok || !time.Now().Before(item.expires) {
		delete(c.m, key)
		var zero V
		return zero, false
	}
	return item.value, true
}

// Set stores value. At capacity it drops the entry closest to expiry, so an
// unbounded key space cannot grow memory.
func (c *TTL[V]) Set(key string, value V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.m[key]; !exists && len(c.m) >= c.max {
		oldest := ""
		for k, item := range c.m {
			if oldest == "" || item.expires.Before(c.m[oldest].expires) {
				oldest = k
			}
		}
		delete(c.m, oldest)
	}
	c.m[key] = entry[V]{value, time.Now().Add(c.ttl)}
}
