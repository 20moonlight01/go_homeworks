package telemetry

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type CacheMetrics struct {
	requests  metric.Int64Counter
	evictions metric.Int64Counter
}

func NewCacheMetrics(meter metric.Meter, size func() int64) (*CacheMetrics, error) {
	requests, err := meter.Int64Counter("tripgo.cache.requests")
	if err != nil {
		return nil, err
	}
	evictions, err := meter.Int64Counter("tripgo.cache.evictions")
	if err != nil {
		return nil, err
	}
	_, err = meter.Int64ObservableGauge("tripgo.cache.size", metric.WithInt64Callback(
		func(_ context.Context, observer metric.Int64Observer) error {
			observer.Observe(size())
			return nil
		},
	))
	if err != nil {
		return nil, err
	}
	return &CacheMetrics{requests: requests, evictions: evictions}, nil
}

func (m *CacheMetrics) RecordRequest(ctx context.Context, result string) {
	m.requests.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

func (m *CacheMetrics) RecordEvictions(ctx context.Context, reason string, count int64) {
	m.evictions.Add(ctx, count, metric.WithAttributes(attribute.String("reason", reason)))
}
