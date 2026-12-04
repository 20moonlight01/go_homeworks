package kafka

import (
	"context"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type consumeTelemetry struct {
	consumed   metric.Int64Counter
	tracer     trace.Tracer
	propagator propagation.TextMapPropagator
}

func newConsumeTelemetry() (*consumeTelemetry, error) {
	counter, err := otel.Meter(telemetryScope).Int64Counter("tripgo.commands.consumed")
	if err != nil {
		return nil, err
	}
	return &consumeTelemetry{consumed: counter, tracer: otel.Tracer(telemetryScope), propagator: otel.GetTextMapPropagator()}, nil
}

func (t *consumeTelemetry) start(ctx context.Context, msg kafkago.Message) (context.Context, trace.Span) {
	carrier := propagation.MapCarrier{}
	for _, header := range msg.Headers {
		carrier.Set(header.Key, string(header.Value))
	}
	ctx = t.propagator.Extract(ctx, carrier)
	return t.tracer.Start(ctx, msg.Topic+" process",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("messaging.system", "kafka"), attribute.String(destinationAttribute, msg.Topic)),
	)
}

func (t *consumeTelemetry) record(ctx context.Context, result string) {
	t.consumed.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}
