package positions

import (
	"sync"

	"github.com/google/uuid"

	"github.com/20moonlight01/go_homeworks/internal/model"
)

type taskState uint8

const (
	queued taskState = iota
	inFlight
	cancelled
)

type pendingSet struct {
	mu  sync.Mutex
	set map[uuid.UUID]taskState
}

func NewPendingSet() *pendingSet {
	return &pendingSet{set: make(map[uuid.UUID]taskState)}
}

func (p *pendingSet) TryAdd(t model.StaleTrip) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.set[t.Id]; ok {
		return false
	}
	p.set[t.Id] = queued
	return true
}

func (p *pendingSet) claim(id uuid.UUID) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	state, ok := p.set[id]
	if !ok || state == inFlight {
		return false
	}
	if state == cancelled {
		delete(p.set, id)
		return false
	}
	p.set[id] = inFlight
	return true
}

func (p *pendingSet) remove(id uuid.UUID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.set, id)
}

func (p *pendingSet) Contains(id uuid.UUID) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.set[id]
	return ok
}

func (p *pendingSet) Cancel(id uuid.UUID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if state, ok := p.set[id]; ok && state == queued {
		p.set[id] = cancelled
	}
}
