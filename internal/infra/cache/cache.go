package cache

import (
	"container/list"
	"context"
	"hash/maphash"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/metric"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

type Cache struct {
	repo        tripReader
	ttl         time.Duration
	readTimeout time.Duration
	seed        maphash.Seed
	shards      []shard
	metrics     *telemetry.CacheMetrics
}

func New(repo tripReader, ttl, readTimeout time.Duration, maxEntries, shardCount int, meter metric.Meter) (*Cache, error) {
	c := &Cache{repo: repo, ttl: ttl, readTimeout: readTimeout, seed: maphash.MakeSeed(), shards: make([]shard, shardCount)}
	for i := range c.shards {
		s := &c.shards[i]
		s.capacity = maxEntries / shardCount
		if i < maxEntries%shardCount {
			s.capacity++
		}
		s.entries = make(map[uuid.UUID]*list.Element)
		s.flights = make(map[uuid.UUID]*flight)
	}
	metrics, err := telemetry.NewCacheMetrics(meter, c.Size)
	if err != nil {
		return nil, err
	}
	c.metrics = metrics
	return c, nil
}

func (c *Cache) GetByID(ctx context.Context, id uuid.UUID) (*trip.Trip, error) {
	ctx, cancel := context.WithTimeout(ctx, c.readTimeout)
	defer cancel()

	s := c.shardFor(id)
	miss := false
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s.mu.Lock()
		value, expired := s.lookup(id, time.Now())
		if value != nil {
			s.mu.Unlock()
			if !miss {
				c.metrics.RecordRequest(ctx, "hit")
			}
			return cloneTrip(value), nil
		}
		f, waiting := s.flights[id]
		if !waiting {
			f = &flight{done: make(chan struct{})}
			s.flights[id] = f
		}
		s.mu.Unlock()

		if !miss {
			c.metrics.RecordRequest(ctx, "miss")
			miss = true
		}
		if expired {
			c.metrics.RecordEvictions(ctx, "ttl", 1)
		}
		if !waiting {
			c.load(ctx, s, id, f)
		} else {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-f.done:
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !f.retry {
			return cloneTrip(f.trip), f.err
		}
	}
}

func (c *Cache) load(ctx context.Context, s *shard, id uuid.UUID, f *flight) {
	returned := false
	defer func() {
		s.mu.Lock()
		f.retry = f.invalidated || !returned || ctx.Err() != nil
		var expired, evicted bool
		if !f.retry && f.err == nil && f.trip != nil {
			now := time.Now()
			expired, evicted = s.put(entry{id: id, trip: f.trip, expiresAt: now.Add(c.ttl)}, now)
		}
		delete(s.flights, id)
		close(f.done)
		s.mu.Unlock()

		if expired {
			c.metrics.RecordEvictions(ctx, "ttl", 1)
		}
		if evicted {
			c.metrics.RecordEvictions(ctx, "size", 1)
		}
	}()
	f.trip, f.err = c.repo.GetByID(ctx, id)
	returned = true
}

func (c *Cache) Invalidate(id uuid.UUID) {
	s := c.shardFor(id)
	s.mu.Lock()
	defer s.mu.Unlock()

	if elem := s.entries[id]; elem != nil {
		s.remove(elem)
	}
	if f := s.flights[id]; f != nil {
		f.invalidated = true
	}
}

func (c *Cache) shardFor(id uuid.UUID) *shard {
	return &c.shards[maphash.Bytes(c.seed, id[:])%uint64(len(c.shards))]
}

func cloneTrip(t *trip.Trip) *trip.Trip {
	if t == nil {
		return nil
	}
	copy := *t
	if t.FinishedAt != nil {
		at := *t.FinishedAt
		copy.FinishedAt = &at
	}
	if t.LastPositionAt != nil {
		at := *t.LastPositionAt
		copy.LastPositionAt = &at
	}
	return &copy
}
