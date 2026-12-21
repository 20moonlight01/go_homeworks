package ratelimit

import (
	"context"
	"math"
	"sync"
	"time"
)

type Bucket struct {
	mu       sync.Mutex
	rate     float64
	capacity float64
	tokens   float64
	updated  time.Time
}

func New(rps, burst int32) *Bucket {
	return &Bucket{rate: float64(rps), capacity: float64(burst), tokens: float64(burst), updated: time.Now()}
}

func (b *Bucket) Wait(ctx context.Context) (bool, error) {
	throttled := false
	for {
		delay, err := b.take(ctx)
		if err != nil || delay == 0 {
			return throttled, err
		}
		throttled = true
		if err := waitForToken(ctx, delay); err != nil {
			return true, err
		}
	}
}

func (b *Bucket) take(ctx context.Context) (time.Duration, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	now := time.Now()
	b.tokens = min(b.capacity, b.tokens+now.Sub(b.updated).Seconds()*b.rate)
	b.updated = now
	if b.tokens >= 1 {
		b.tokens--
		return 0, nil
	}

	missing := 1 - b.tokens
	return time.Duration(math.Ceil(missing / b.rate * float64(time.Second))), nil
}

func waitForToken(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}
