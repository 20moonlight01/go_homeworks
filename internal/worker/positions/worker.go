package positions

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/20moonlight01/go_homeworks/internal/model"
)

type WorkerPool struct {
	queue         <-chan model.StaleTrip
	pending       *pendingSet
	gateway       pushGateway
	workers       int
	timeout       time.Duration
	logger        *slog.Logger
	metrics       workerMetrics
	wg            *sync.WaitGroup
	activeWorkers atomic.Int64
}

func NewWorkerPool(
	queue <-chan model.StaleTrip,
	pending *pendingSet,
	gateway pushGateway,
	workers int,
	timeout time.Duration,
	logger *slog.Logger,
	metrics workerMetrics,
	wg *sync.WaitGroup,
) *WorkerPool {
	return &WorkerPool{
		queue:   queue,
		pending: pending,
		gateway: gateway,
		workers: workers,
		timeout: timeout,
		logger:  logger,
		metrics: metrics,
		wg:      wg,
	}
}

func (p *WorkerPool) SetMetrics(metrics workerMetrics) {
	p.metrics = metrics
}

func (p *WorkerPool) ActiveWorkers() int64 {
	return p.activeWorkers.Load()
}

func (p *WorkerPool) Run(ctx context.Context) {
	p.logger.InfoContext(ctx, "workers started", "count", p.workers)
	for i := 0; i < p.workers; i++ {
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			p.workerLoop(ctx)
		}()
	}
}

func (p *WorkerPool) workerLoop(ctx context.Context) {
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case trip, ok := <-p.queue:
			if !ok || ctx.Err() != nil {
				return
			}
			p.handle(ctx, trip)
		}
	}
}

func (p *WorkerPool) handle(ctx context.Context, trip model.StaleTrip) {
	if !p.pending.claim(trip.Id) {
		p.metrics.IncPositionRequest(ctx, "cancelled")
		return
	}
	defer p.pending.remove(trip.Id)
	p.activeWorkers.Add(1)
	defer p.activeWorkers.Add(-1)

	tracer := otel.Tracer("tripgo-worker")
	ctx, span := tracer.Start(ctx, "push.request",
		trace.WithNewRoot(),
		trace.WithLinks(trace.Link{SpanContext: trip.CheckSpanContext}),
		trace.WithAttributes(
			attribute.String("trip_id", trip.Id.String()),
			attribute.String("driver_id", trip.DriverId.String()),
		),
	)
	defer span.End()

	reqCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	start := time.Now()
	defer func() {
		if recovered := recover(); recovered != nil {
			err := fmt.Errorf("push request panic: %v", recovered)
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			p.metrics.IncPositionRequest(ctx, "error")
			p.metrics.RecordRequestDuration(ctx, time.Since(start).Seconds(), "error")
			p.logger.ErrorContext(ctx, "push request panicked", "trip_id", trip.Id, "error", err, "stack", string(debug.Stack()))
		}
	}()
	err := p.gateway.RequestPosition(reqCtx, trip.Id, trip.DriverId)
	duration := time.Since(start).Seconds()

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())

		p.metrics.IncPositionRequest(ctx, "error")
		p.metrics.RecordRequestDuration(ctx, duration, "error")
		p.logger.WarnContext(ctx, "push request failed", "trip_id", trip.Id, "error", err)
		return
	}

	p.metrics.IncPositionRequest(ctx, "success")
	p.metrics.RecordRequestDuration(ctx, duration, "success")
	p.logger.InfoContext(ctx, "push request sent", "trip_id", trip.Id)
}
