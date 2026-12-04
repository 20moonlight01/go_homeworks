package kafka

import (
	"context"
	"log/slog"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel/codes"
)

type commandProcessor struct {
	handler   commandHandler
	logger    *slog.Logger
	telemetry *consumeTelemetry
	dlq       *deadLetterPublisher
}

func (p *commandProcessor) handleMessage(ctx context.Context, msg kafkago.Message) error {
	ctx, span := p.telemetry.start(ctx, msg)
	defer span.End()

	created, err := p.handler.Handle(ctx, msg.Value)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "command processing failed")
		if ctx.Err() != nil {
			return ctx.Err()
		}
		logger := p.logger.With("topic", msg.Topic, "partition", msg.Partition, "offset", msg.Offset, "dlq_topic", p.dlq.topic)
		if publishErr := p.dlq.publish(ctx, msg, err); publishErr != nil {
			logger.ErrorContext(ctx, "send trip command to DLQ failed; offset not committed", "error", err, "dlq_error", publishErr)
			return publishErr
		}
		logger.ErrorContext(ctx, "trip command sent to DLQ", "error", err)
		p.telemetry.record(ctx, "dlq")
		return nil
	}

	result := "ok"
	if !created {
		result = "duplicate"
	}
	p.telemetry.record(ctx, result)
	return nil
}
