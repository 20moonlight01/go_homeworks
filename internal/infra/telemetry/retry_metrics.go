package telemetry

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type RetryOutcome string

const (
	RetryAttempt   RetryOutcome = "retry"
	RetrySuccess   RetryOutcome = "success"
	RetryExhausted RetryOutcome = "exhausted"
)

type RetryMetrics struct {
	attempts metric.Int64Counter
}

func NewRetryMetrics(meter metric.Meter) (*RetryMetrics, error) {
	attempts, err := meter.Int64Counter("tripgo.retry.attempts")
	if err != nil {
		return nil, err
	}
	return &RetryMetrics{attempts: attempts}, nil
}

func (m *RetryMetrics) RecordOutcome(ctx context.Context, operation string, outcome RetryOutcome) {
	m.attempts.Add(ctx, 1, metric.WithAttributes(attribute.String("operation", operation), attribute.String("outcome", string(outcome))))
}
