package internal

import (
	"time"

	"github.com/dgraph-io/ristretto/v2"
)

// Cache wraps ristretto with a simple key-value interface.
// Uses entry-count based eviction (each item has cost=1).
type Cache struct {
	store *ristretto.Cache[string, any]
}

func NewCache(maxEntries int64) (*Cache, error) {
	store, err := ristretto.NewCache(&ristretto.Config[string, any]{
		// NumCounters should be ~10x max entries for good hit ratio
		NumCounters: maxEntries * 10,
		// MaxCost is total "cost" budget - with cost=1 per item, this is max entries
		MaxCost:     maxEntries,
		BufferItems: 64,
	})
	if err != nil {
		return nil, err
	}
	return &Cache{store: store}, nil
}

func (c *Cache) Get(key string) (any, bool) {
	return c.store.Get(key)
}

func (c *Cache) Set(key string, value any, ttl time.Duration) {
	// cost=1 means each entry counts as 1 toward MaxCost
	c.store.SetWithTTL(key, value, 1, ttl)
}

func (c *Cache) Close() {
	c.store.Close()
}
