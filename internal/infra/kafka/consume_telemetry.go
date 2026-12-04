package kafka

import (
	"context"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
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

func (c *Consumer) handleMessage(ctx context.Context, msg kafkago.Message, telemetry *consumeTelemetry) error {
	carrier := propagation.MapCarrier{}
	for _, header := range msg.Headers {
		carrier.Set(header.Key, string(header.Value))
	}
	ctx = telemetry.propagator.Extract(ctx, carrier)
	ctx, span := telemetry.tracer.Start(ctx, msg.Topic+" process",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("messaging.system", "kafka"), attribute.String(destinationAttribute, msg.Topic)),
	)
	defer span.End()

	created, err := c.handler.Handle(ctx, msg.Value)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "command processing failed")
		c.logger.ErrorContext(ctx, "process trip command failed", "topic", msg.Topic, "partition", msg.Partition, "offset", msg.Offset, "error", err)
		return err
	}
	result := "ok"
	if !created {
		result = "duplicate"
	}
	telemetry.consumed.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
	return nil
}
