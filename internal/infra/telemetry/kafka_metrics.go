package telemetry

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const KafkaDestinationAttribute = "messaging.destination.name"

type CommandResult string

const (
	CommandProcessed    CommandResult = "ok"
	CommandDuplicate    CommandResult = "duplicate"
	CommandDeadLettered CommandResult = "dlq"
)

type KafkaMetrics struct {
	publishDuration  metric.Float64Histogram
	eventsPublished  metric.Int64Counter
	commandsConsumed metric.Int64Counter
}

func NewKafkaMetrics(meter metric.Meter) (*KafkaMetrics, error) {
	duration, err := meter.Float64Histogram("messaging.publish.duration", metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}
	events, err := meter.Int64Counter("tripgo.events.published")
	if err != nil {
		return nil, err
	}
	commands, err := meter.Int64Counter("tripgo.commands.consumed")
	if err != nil {
		return nil, err
	}
	return &KafkaMetrics{publishDuration: duration, eventsPublished: events, commandsConsumed: commands}, nil
}

func (m *KafkaMetrics) RecordPublishDuration(ctx context.Context, topic string, elapsed time.Duration) {
	m.publishDuration.Record(ctx, elapsed.Seconds(), metric.WithAttributes(attribute.String(KafkaDestinationAttribute, topic)))
}

func (m *KafkaMetrics) CountEventPublishResult(ctx context.Context, eventType string, err error) {
	result := "ok"
	if err != nil {
		result = "error"
	}
	m.eventsPublished.Add(ctx, 1, metric.WithAttributes(attribute.String("event_type", eventType), attribute.String("result", result)))
}

func (m *KafkaMetrics) CountCommandResult(ctx context.Context, result CommandResult) {
	m.commandsConsumed.Add(ctx, 1, metric.WithAttributes(attribute.String("result", string(result))))
}

func RegisterConsumerLagGauge(meter metric.Meter, readLag func(context.Context) (int64, bool)) (metric.Registration, error) {
	gauge, err := meter.Int64ObservableGauge("tripgo.consumer.lag")
	if err != nil {
		return nil, err
	}
	return meter.RegisterCallback(func(ctx context.Context, observer metric.Observer) error {
		if lag, ok := readLag(ctx); ok {
			observer.ObserveInt64(gauge, lag)
		}
		return nil
	}, gauge)
}
