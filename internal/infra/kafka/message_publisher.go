package kafka

import (
	"context"
	"time"

	kafkago "github.com/segmentio/kafka-go"

	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

type messagePublisher struct {
	writer               messageWriter
	timeout              time.Duration
	metrics              *telemetry.KafkaMetrics
	tracing              kafkaTracing
	propagatePublishSpan bool
}

func (p *messagePublisher) publishMessage(ctx context.Context, msg kafkago.Message) error {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	ctx, span := p.tracing.startPublishSpan(ctx, msg.Topic)
	defer span.End()
	if p.propagatePublishSpan {
		p.tracing.injectTraceHeaders(ctx, &msg)
	}

	start := time.Now()
	err := p.writer.WriteMessages(ctx, msg)
	p.metrics.RecordPublishDuration(ctx, msg.Topic, time.Since(start))
	if err != nil {
		recordKafkaSpanError(span, err, "publish failed")
	}
	return err
}
