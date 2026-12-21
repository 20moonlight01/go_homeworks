package cache

import (
	"context"
	"time"
)

func (c *Cache) Run(ctx context.Context) {
	ticker := time.NewTicker(c.ttl)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			c.expire(ctx, now)
		}
	}
}

func (c *Cache) expire(ctx context.Context, now time.Time) {
	var removed int64
	for i := range c.shards {
		if ctx.Err() != nil {
			break
		}
		s := &c.shards[i]
		s.mu.Lock()
		for _, elem := range s.entries {
			if !now.Before(elem.Value.(entry).expiresAt) {
				s.remove(elem)
				removed++
			}
		}
		s.mu.Unlock()
	}
	if removed > 0 {
		c.metrics.RecordEvictions(ctx, "ttl", removed)
	}
}

func (c *Cache) Size() int64 {
	var size int64
	for i := range c.shards {
		s := &c.shards[i]
		s.mu.Lock()
		size += int64(len(s.entries))
		s.mu.Unlock()
	}
	return size
}
