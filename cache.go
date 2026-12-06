package gifsso

import (
	"container/list"
	"sync"
	"time"
)

type cacheEntry struct {
	key       string
	data      []byte
	expiresAt time.Time
}

type responseCache struct {
	mu         sync.Mutex
	ttl        time.Duration
	maxEntries int
	entries    map[string]*list.Element
	order      *list.List
}

func newResponseCache(ttl time.Duration, maxEntries int) *responseCache {
	return &responseCache{
		ttl:        ttl,
		maxEntries: maxEntries,
		entries:    make(map[string]*list.Element, maxEntries),
		order:      list.New(),
	}
}

func (c *responseCache) get(key string, now time.Time) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	elem, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	entry := elem.Value.(*cacheEntry)
	if !now.Before(entry.expiresAt) {
		c.removeElementLocked(elem)
		return nil, false
	}
	c.order.MoveToFront(elem)
	return entry.data, true
}

func (c *responseCache) set(key string, data []byte, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()

	copied := make([]byte, len(data))
	copy(copied, data)
	expiresAt := now.Add(c.ttl)

	if elem, ok := c.entries[key]; ok {
		entry := elem.Value.(*cacheEntry)
		entry.data = copied
		entry.expiresAt = expiresAt
		c.order.MoveToFront(elem)
		return
	}

	c.evictExpiredLocked(now)
	for len(c.entries) >= c.maxEntries {
		back := c.order.Back()
		if back == nil {
			break
		}
		c.removeElementLocked(back)
	}

	elem := c.order.PushFront(&cacheEntry{
		key:       key,
		data:      copied,
		expiresAt: expiresAt,
	})
	c.entries[key] = elem
}

func (c *responseCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	clear(c.entries)
	c.order.Init()
}

func (c *responseCache) evictExpiredLocked(now time.Time) {
	for elem := c.order.Back(); elem != nil; {
		prev := elem.Prev()
		entry := elem.Value.(*cacheEntry)
		if !now.Before(entry.expiresAt) {
			c.removeElementLocked(elem)
		}
		elem = prev
	}
}

func (c *responseCache) removeElementLocked(elem *list.Element) {
	c.order.Remove(elem)
	entry := elem.Value.(*cacheEntry)
	delete(c.entries, entry.key)
}
