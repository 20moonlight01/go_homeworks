package kafka

import (
	"context"
	"log/slog"

	kafkago "github.com/segmentio/kafka-go"

	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

type commandProcessor struct {
	handler commandHandler
	logger  *slog.Logger
	metrics *telemetry.KafkaMetrics
	tracing kafkaTracing
	dlq     *deadLetterPublisher
}

func (p *commandProcessor) processCommand(ctx context.Context, msg kafkago.Message) error {
	ctx, span := p.tracing.startCommandProcessingSpan(ctx, msg)
	defer span.End()

	created, err := p.handler.Handle(ctx, msg.Value)
	if err != nil {
		recordKafkaSpanError(span, err, "command processing failed")
		if ctx.Err() != nil {
			return ctx.Err()
		}
		logger := p.logger.With("topic", msg.Topic, "partition", msg.Partition, "offset", msg.Offset, "dlq_topic", p.dlq.topic)
		if publishErr := p.dlq.publishDeadLetter(ctx, msg, err); publishErr != nil {
			logger.ErrorContext(ctx, "send trip command to DLQ failed; offset not committed", "error", err, "dlq_error", publishErr)
			return publishErr
		}
		logger.ErrorContext(ctx, "trip command sent to DLQ", "error", err)
		p.metrics.CountCommandResult(ctx, telemetry.CommandDeadLettered)
		return nil
	}

	result := telemetry.CommandProcessed
	if !created {
		result = telemetry.CommandDuplicate
	}
	p.metrics.CountCommandResult(ctx, result)
	return nil
}
