package telemetry

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type RateLimitMetrics struct {
	decisions metric.Int64Counter
}

func NewRateLimitMetrics(meter metric.Meter) (*RateLimitMetrics, error) {
	decisions, err := meter.Int64Counter("tripgo.ratelimit.decisions")
	if err != nil {
		return nil, err
	}
	return &RateLimitMetrics{decisions: decisions}, nil
}

func (m *RateLimitMetrics) RecordDecision(ctx context.Context, operation string, throttled bool) {
	result := "allowed"
	if throttled {
		result = "throttled"
	}
	m.decisions.Add(ctx, 1, metric.WithAttributes(attribute.String("operation", operation), attribute.String("result", result)))
}
