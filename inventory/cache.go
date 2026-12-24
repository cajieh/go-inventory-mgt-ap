package inventory

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	cacheTTL        = 30 * time.Second
	maxCacheEntries = 128
	maxEntryBytes   = 256 << 10
)

type cacheEntry struct {
	data    []byte
	expires time.Time
}

type readCache struct {
	mu         sync.Mutex
	entries    map[string]cacheEntry
	generation uint64
	now        func() time.Time
}

func newReadCache(now func() time.Time) *readCache {
	return &readCache{entries: make(map[string]cacheEntry), now: now}
}

func (cache *readCache) get(key string) ([]byte, uint64) {
	cache.mu.Lock()
	defer cache.mu.Unlock()

	if entry, ok := cache.entries[key]; ok && cache.now().Before(entry.expires) {
		return entry.data, cache.generation
	}
	return nil, cache.generation
}

func (cache *readCache) put(key string, data []byte, generation uint64) {
	if len(key)+len(data) > maxEntryBytes {
		return
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()

	// A write may have committed while the database read was in flight.
	if generation != cache.generation {
		return
	}
	if _, exists := cache.entries[key]; !exists && len(cache.entries) >= maxCacheEntries {
		var oldest string
		var earliest time.Time
		for k, entry := range cache.entries {
			if earliest.IsZero() || entry.expires.Before(earliest) {
				oldest, earliest = k, entry.expires
			}
		}
		delete(cache.entries, oldest)
	}
	cache.entries[key] = cacheEntry{data: data, expires: cache.now().Add(cacheTTL)}
}

func (cache *readCache) invalidate() {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	cache.generation++
	clear(cache.entries)
}

func (cache *readCache) serve(c *gin.Context, key string, load func() (any, bool)) {
	data, generation := cache.get(key)
	if data != nil {
		c.Header("X-Cache", "HIT")
	} else {
		value, ok := load()
		if !ok {
			return
		}
		var err error
		data, err = json.Marshal(value)
		if err != nil {
			internalError(c)
			return
		}
		cache.put(key, data, generation)
		c.Header("X-Cache", "MISS")
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", data)
}
