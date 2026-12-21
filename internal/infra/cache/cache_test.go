package cache_test

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/goleak"
	"go.uber.org/mock/gomock"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
	"github.com/20moonlight01/go_homeworks/internal/infra/cache"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func newCache(t *testing.T, maxEntries, shards int) (*cache.Cache, *MocktripReader) {
	t.Helper()
	repo := NewMocktripReader(gomock.NewController(t))
	c, err := cache.New(repo, time.Second, 3*time.Second, maxEntries, shards, noop.NewMeterProvider().Meter("test"))
	require.NoError(t, err)
	return c, repo
}

func TestCache_MissLoadsFromRepository(t *testing.T) {
	c, repo := newCache(t, 4, 2)
	want := &trip.Trip{Id: uuid.New(), Status: trip.StatusActive}
	repo.EXPECT().GetByID(gomock.Any(), want.Id).Return(want, nil)

	got, err := c.GetByID(t.Context(), want.Id)
	require.NoError(t, err)
	require.Equal(t, want, got)
	require.EqualValues(t, 1, c.Size())
}

func TestCache_HitSkipsRepository(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, repo := newCache(t, 4, 2)
		want := &trip.Trip{Id: uuid.New(), Status: trip.StatusActive}
		repo.EXPECT().GetByID(gomock.Any(), want.Id).Return(want, nil)
		_, err := c.GetByID(t.Context(), want.Id)
		require.NoError(t, err)

		got, err := c.GetByID(t.Context(), want.Id)
		require.NoError(t, err)
		require.Equal(t, want, got)
	})
}

func TestCache_ExpiresAtTTLDespiteHit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, repo := newCache(t, 4, 2)
		id := uuid.New()
		gomock.InOrder(
			repo.EXPECT().GetByID(gomock.Any(), id).Return(&trip.Trip{Id: id, Price: 1}, nil),
			repo.EXPECT().GetByID(gomock.Any(), id).Return(&trip.Trip{Id: id, Price: 2}, nil),
		)
		getPrice := func() int64 {
			got, err := c.GetByID(t.Context(), id)
			require.NoError(t, err)
			return got.Price
		}
		require.EqualValues(t, 1, getPrice())
		time.Sleep(900 * time.Millisecond)
		require.EqualValues(t, 1, getPrice())
		time.Sleep(100 * time.Millisecond)
		require.EqualValues(t, 2, getPrice())
	})
}

func TestCache_EvictsLeastRecentlyUsed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, repo := newCache(t, 2, 1)
		a, b, d := uuid.New(), uuid.New(), uuid.New()
		gomock.InOrder(
			repo.EXPECT().GetByID(gomock.Any(), a).Return(&trip.Trip{Id: a}, nil),
			repo.EXPECT().GetByID(gomock.Any(), b).Return(&trip.Trip{Id: b}, nil),
			repo.EXPECT().GetByID(gomock.Any(), d).Return(&trip.Trip{Id: d}, nil),
			repo.EXPECT().GetByID(gomock.Any(), b).Return(&trip.Trip{Id: b}, nil),
		)
		for _, id := range []uuid.UUID{a, b, a, d, a, b} {
			got, err := c.GetByID(t.Context(), id)
			require.NoError(t, err)
			require.Equal(t, id, got.Id)
			require.LessOrEqual(t, c.Size(), int64(2))
		}
	})
}

func TestCache_OneHundredConcurrentMissesUseOneRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, repo := newCache(t, 4, 2)
		id := uuid.New()
		release := make(chan struct{})
		want := &trip.Trip{Id: id, Status: trip.StatusActive}
		repo.EXPECT().GetByID(gomock.Any(), id).DoAndReturn(func(context.Context, uuid.UUID) (*trip.Trip, error) {
			<-release
			return want, nil
		})
		const callers = 100
		type result struct {
			trip *trip.Trip
			err  error
		}
		results := make(chan result, callers)
		var wg sync.WaitGroup
		for range callers {
			wg.Go(func() {
				got, err := c.GetByID(t.Context(), id)
				results <- result{trip: got, err: err}
			})
		}
		synctest.Wait()
		close(release)
		wg.Wait()
		close(results)
		require.Len(t, results, callers)
		for got := range results {
			require.NoError(t, got.err)
			require.Equal(t, want, got.trip)
		}
	})
}
