package cache

import (
	"container/list"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
)

type entry struct {
	id        uuid.UUID
	trip      *trip.Trip
	expiresAt time.Time
}

type flight struct {
	done        chan struct{}
	trip        *trip.Trip
	err         error
	invalidated bool
	retry       bool
}

type shard struct {
	mu       sync.Mutex
	capacity int
	entries  map[uuid.UUID]*list.Element
	lru      list.List
	flights  map[uuid.UUID]*flight
}

func (s *shard) lookup(id uuid.UUID, now time.Time) (*trip.Trip, bool) {
	elem := s.entries[id]
	if elem == nil {
		return nil, false
	}
	item := elem.Value.(entry)
	if !now.Before(item.expiresAt) {
		s.remove(elem)
		return nil, true
	}
	s.lru.MoveToFront(elem)
	return item.trip, false
}

func (s *shard) put(item entry, now time.Time) (expired, evicted bool) {
	if len(s.entries) == s.capacity {
		tail := s.lru.Back()
		expired = !now.Before(tail.Value.(entry).expiresAt)
		s.remove(tail)
		evicted = !expired
	}
	s.entries[item.id] = s.lru.PushFront(item)
	return expired, evicted
}

func (s *shard) remove(elem *list.Element) {
	delete(s.entries, elem.Value.(entry).id)
	s.lru.Remove(elem)
}
