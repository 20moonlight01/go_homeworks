package positions_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/20moonlight01/go_homeworks/internal/model"
	pos "github.com/20moonlight01/go_homeworks/internal/worker/positions"
)

func TestWorker_CancelledByPosition(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	gateway := NewMockpushGateway(ctrl)
	metrics := NewMockworkerMetrics(ctrl)

	trip := model.StaleTrip{Id: uuid.New(), DriverId: uuid.New()}
	pending := pos.NewPendingSet()
	pending.TryAdd(trip)

	queue := make(chan model.StaleTrip, 1)
	queue <- trip

	pending.Cancel(trip.Id)
	assert.False(t, pending.TryAdd(trip), "старый элемент канала не должен ожить на новом тике")

	gateway.EXPECT().RequestPosition(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

	metrics.EXPECT().IncPositionRequest(gomock.Any(), "cancelled")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var wg sync.WaitGroup
	pool := pos.NewWorkerPool(queue, pending, gateway, 1, time.Second, slog.Default(), metrics, &wg)
	pool.Run(ctx)

	close(queue)
	wg.Wait()
}

func TestWorkerPool_IdleWorkersAreNotActive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		queue := make(chan model.StaleTrip)
		var wg sync.WaitGroup
		pool := pos.NewWorkerPool(queue, pos.NewPendingSet(), nil, 2, time.Second, slog.Default(), nil, &wg)
		pool.Run(context.Background())
		synctest.Wait()
		assert.Zero(t, pool.ActiveWorkers())
		close(queue)
		wg.Wait()
	})
}

func TestWorkerPool_Concurrency(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	const workers = 4
	const tasks = 20

	gateway := NewMockpushGateway(ctrl)
	metrics := NewMockworkerMetrics(ctrl)

	started := make(chan struct{}, tasks)
	release := make(chan struct{})

	gateway.EXPECT().
		RequestPosition(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, _, _ uuid.UUID) error {
			started <- struct{}{}
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}).
		Times(tasks)

	metrics.EXPECT().IncPositionRequest(gomock.Any(), "success").Times(tasks)
	metrics.EXPECT().RecordRequestDuration(gomock.Any(), gomock.Any(), "success").Times(tasks)

	pending := pos.NewPendingSet()
	queue := make(chan model.StaleTrip, tasks)
	for i := 0; i < tasks; i++ {
		trip := model.StaleTrip{Id: uuid.New(), DriverId: uuid.New()}
		pending.TryAdd(trip)
		queue <- trip
	}
	close(queue)

	var wg sync.WaitGroup
	pool := pos.NewWorkerPool(queue, pending, gateway, workers, 5*time.Second, slog.Default(), metrics, &wg)
	pool.Run(context.Background())

	for i := 0; i < workers; i++ {
		waitSignal(t, started)
	}
	assert.EqualValues(t, workers, pool.ActiveWorkers())
	close(release)
	wg.Wait()
	assert.Zero(t, pool.ActiveWorkers())
}

func TestWorker_PushError(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	gateway := NewMockpushGateway(ctrl)
	metrics := NewMockworkerMetrics(ctrl)

	trip1 := model.StaleTrip{Id: uuid.New(), DriverId: uuid.New()}
	trip2 := model.StaleTrip{Id: uuid.New(), DriverId: uuid.New()}
	pending := pos.NewPendingSet()
	pending.TryAdd(trip1)
	pending.TryAdd(trip2)

	queue := make(chan model.StaleTrip, 2)
	queue <- trip1
	queue <- trip2

	gateway.EXPECT().
		RequestPosition(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(errors.New("push failed")).
		Times(2)

	metrics.EXPECT().IncPositionRequest(gomock.Any(), "error").Times(2)
	metrics.EXPECT().RecordRequestDuration(gomock.Any(), gomock.Any(), "error").Times(2)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var wg sync.WaitGroup
	pool := pos.NewWorkerPool(queue, pending, gateway, 1, time.Second, slog.Default(), metrics, &wg)
	pool.Run(ctx)

	close(queue)
	wg.Wait()
}

func TestWorkerPool_DrainOnQueueClose(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	gateway := NewMockpushGateway(ctrl)
	metrics := NewMockworkerMetrics(ctrl)

	const tasks = 5
	processed := make(chan struct{}, tasks)
	firstStarted := make(chan struct{})
	release := make(chan struct{})

	pending := pos.NewPendingSet()
	queue := make(chan model.StaleTrip, tasks)
	var ids []uuid.UUID
	for i := 0; i < tasks; i++ {
		trip := model.StaleTrip{Id: uuid.New(), DriverId: uuid.New()}
		ids = append(ids, trip.Id)
		pending.TryAdd(trip)
		queue <- trip
	}

	gateway.EXPECT().
		RequestPosition(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, tripID, driverID uuid.UUID) error {
			if tripID == ids[0] {
				close(firstStarted)
				select {
				case <-release:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			processed <- struct{}{}
			return nil
		}).
		Times(tasks)

	metrics.EXPECT().IncPositionRequest(gomock.Any(), "success").Times(tasks)
	metrics.EXPECT().RecordRequestDuration(gomock.Any(), gomock.Any(), "success").Times(tasks)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var wg sync.WaitGroup
	pool := pos.NewWorkerPool(queue, pending, gateway, 1, 5*time.Second, slog.Default(), metrics, &wg)
	pool.Run(ctx)

	waitSignal(t, firstStarted)
	close(queue)
	close(release)
	wg.Wait()

	assert.Len(t, processed, tasks)
	for _, id := range ids {
		assert.False(t, pending.Contains(id), "pending должен быть очищен после обработки")
	}
}

func TestWorker_ContinuesAfterPushPanic(t *testing.T) {
	ctrl := gomock.NewController(t)
	gateway := NewMockpushGateway(ctrl)
	metrics := NewMockworkerMetrics(ctrl)
	pending := pos.NewPendingSet()
	first, next := model.StaleTrip{Id: uuid.New()}, model.StaleTrip{Id: uuid.New()}
	queue := make(chan model.StaleTrip, 2)
	pending.TryAdd(first)
	pending.TryAdd(next)
	queue <- first
	queue <- next
	close(queue)

	gomock.InOrder(
		gateway.EXPECT().RequestPosition(gomock.Any(), first.Id, first.DriverId).
			Do(func(context.Context, uuid.UUID, uuid.UUID) { panic("push gateway panic") }),
		gateway.EXPECT().RequestPosition(gomock.Any(), next.Id, next.DriverId).Return(nil),
	)
	for _, result := range []string{"error", "success"} {
		metrics.EXPECT().IncPositionRequest(gomock.Any(), result)
		metrics.EXPECT().RecordRequestDuration(gomock.Any(), gomock.Any(), result)
	}

	var wg sync.WaitGroup
	pool := pos.NewWorkerPool(queue, pending, gateway, 1, time.Second, slog.Default(), metrics, &wg)
	pool.Run(context.Background())
	wg.Wait()
	assert.False(t, pending.Contains(first.Id))
	assert.Zero(t, pool.ActiveWorkers())
}

func TestWorkerPool_CancelStopsPushAndDropsQueue(t *testing.T) {
	ctrl := gomock.NewController(t)
	gateway := NewMockpushGateway(ctrl)
	metrics := NewMockworkerMetrics(ctrl)
	pending := pos.NewPendingSet()
	first, next := model.StaleTrip{Id: uuid.New()}, model.StaleTrip{Id: uuid.New()}
	queue := make(chan model.StaleTrip, 2)
	pending.TryAdd(first)
	pending.TryAdd(next)
	queue <- first
	queue <- next
	close(queue)

	started := make(chan struct{})
	gateway.EXPECT().RequestPosition(gomock.Any(), first.Id, first.DriverId).
		DoAndReturn(func(ctx context.Context, _, _ uuid.UUID) error {
			close(started)
			<-ctx.Done()
			assert.ErrorIs(t, ctx.Err(), context.Canceled)
			return ctx.Err()
		})
	metrics.EXPECT().IncPositionRequest(gomock.Any(), "error")
	metrics.EXPECT().RecordRequestDuration(gomock.Any(), gomock.Any(), "error")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var wg sync.WaitGroup
	pool := pos.NewWorkerPool(queue, pending, gateway, 1, 5*time.Second, slog.Default(), metrics, &wg)
	pool.Run(ctx)
	waitSignal(t, started)
	cancel()
	wg.Wait()
	assert.Len(t, queue, 1)
}

func waitSignal(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "не дождались сигнала")
	}
}
