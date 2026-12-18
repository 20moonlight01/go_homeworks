package ratelimit

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestBucket_RefillsTenTokensPerSecond(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := New(10, 1)
		_, err := bucket.Wait(t.Context())
		require.NoError(t, err)

		start := time.Now()
		for i := 1; i <= 10; i++ {
			throttled, err := bucket.Wait(t.Context())
			require.NoError(t, err)
			require.True(t, throttled)
			require.Equal(t, time.Duration(i)*100*time.Millisecond, time.Since(start))
		}
	})
}

func TestBucket_Burst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := New(10, 3)
		time.Sleep(10 * time.Second)
		start := time.Now()
		for range 3 {
			throttled, err := bucket.Wait(t.Context())
			require.NoError(t, err)
			require.False(t, throttled)
		}
		require.Zero(t, time.Since(start))

		throttled, err := bucket.Wait(t.Context())
		require.NoError(t, err)
		require.True(t, throttled)
		require.Equal(t, 100*time.Millisecond, time.Since(start))
	})
}

func TestBucket_ConcurrentWaitersShareTokens(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const callers = 13
		bucket := New(10, 3)
		start := time.Now()
		type result struct {
			elapsed time.Duration
			err     error
		}
		results := make(chan result, callers)
		var wg sync.WaitGroup
		for range callers {
			wg.Go(func() {
				_, err := bucket.Wait(t.Context())
				results <- result{elapsed: time.Since(start), err: err}
			})
		}
		wg.Wait()
		close(results)

		counts := make(map[time.Duration]int)
		for got := range results {
			require.NoError(t, got.err)
			counts[got.elapsed]++
		}
		require.Equal(t, 3, counts[0])
		for i := 1; i <= 10; i++ {
			require.Equal(t, 1, counts[time.Duration(i)*100*time.Millisecond])
		}
	})
}
