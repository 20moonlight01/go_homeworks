package kafka

import (
	"context"
	"time"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const (
	telemetryScope       = "tripgo-kafka"
	destinationAttribute = "messaging.destination.name"
)

type brokerPublishTelemetry struct {
	duration metric.Float64Histogram
	tracer   trace.Tracer
}

type publishTelemetry struct {
	*brokerPublishTelemetry
	published  metric.Int64Counter
	propagator propagation.TextMapPropagator
}

func newBrokerPublishTelemetry(meter metric.Meter, tracer trace.Tracer) (*brokerPublishTelemetry, error) {
	duration, err := meter.Float64Histogram("messaging.publish.duration", metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}
	return &brokerPublishTelemetry{duration: duration, tracer: tracer}, nil
}

func newPublishTelemetry(meter metric.Meter, tracer trace.Tracer, propagator propagation.TextMapPropagator) (*publishTelemetry, error) {
	brokerTelemetry, err := newBrokerPublishTelemetry(meter, tracer)
	if err != nil {
		return nil, err
	}
	published, err := meter.Int64Counter("tripgo.events.published")
	if err != nil {
		return nil, err
	}
	return &publishTelemetry{brokerPublishTelemetry: brokerTelemetry, published: published, propagator: propagator}, nil
}

func (t *brokerPublishTelemetry) start(ctx context.Context, topic string) (context.Context, trace.Span) {
	return t.tracer.Start(ctx, topic+" publish",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(attribute.String("messaging.system", "kafka"), attribute.String(destinationAttribute, topic)),
	)
}

func (t *publishTelemetry) inject(ctx context.Context, msg *kafkago.Message) {
	carrier := propagation.MapCarrier{}
	t.propagator.Inject(ctx, carrier)
	for key, value := range carrier {
		msg.Headers = append(msg.Headers, kafkago.Header{Key: key, Value: []byte(value)})
	}
}

func (t *brokerPublishTelemetry) record(ctx context.Context, span trace.Span, topic string, startedAt time.Time, err error) {
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "publish failed")
	}
	t.duration.Record(ctx, time.Since(startedAt).Seconds(), metric.WithAttributes(attribute.String(destinationAttribute, topic)))
}

func (t *publishTelemetry) record(ctx context.Context, span trace.Span, topic string, startedAt time.Time, err error) {
	t.brokerPublishTelemetry.record(ctx, span, topic, startedAt, err)
	result := "ok"
	if err != nil {
		result = "error"
	}
	t.published.Add(ctx, 1, metric.WithAttributes(attribute.String("event_type", tripCompletedType), attribute.String("result", result)))
}
