package kafka

import (
	"context"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

const telemetryScope = "tripgo-kafka"

type kafkaTracing struct {
	tracer     trace.Tracer
	propagator propagation.TextMapPropagator
}

func newKafkaTracing() kafkaTracing {
	return kafkaTracing{tracer: otel.Tracer(telemetryScope), propagator: otel.GetTextMapPropagator()}
}

func (t kafkaTracing) startPublishSpan(ctx context.Context, topic string) (context.Context, trace.Span) {
	return t.tracer.Start(ctx, topic+" publish",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(attribute.String("messaging.system", "kafka"), attribute.String(telemetry.KafkaDestinationAttribute, topic)),
	)
}

func (t kafkaTracing) injectTraceHeaders(ctx context.Context, msg *kafkago.Message) {
	carrier := propagation.MapCarrier{}
	t.propagator.Inject(ctx, carrier)
	for key, value := range carrier {
		msg.Headers = append(msg.Headers, kafkago.Header{Key: key, Value: []byte(value)})
	}
}

func (t kafkaTracing) startCommandProcessingSpan(ctx context.Context, msg kafkago.Message) (context.Context, trace.Span) {
	carrier := propagation.MapCarrier{}
	for _, header := range msg.Headers {
		carrier.Set(header.Key, string(header.Value))
	}
	ctx = t.propagator.Extract(ctx, carrier)
	return t.tracer.Start(ctx, msg.Topic+" process",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.String("messaging.system", "kafka"), attribute.String(telemetry.KafkaDestinationAttribute, msg.Topic)),
	)
}

func recordKafkaSpanError(span trace.Span, err error, description string) {
	span.RecordError(err)
	span.SetStatus(codes.Error, description)
}
