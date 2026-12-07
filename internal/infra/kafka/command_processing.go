package kafka

import (
	"context"

	kafkago "github.com/segmentio/kafka-go"

	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

type commandProcessor struct {
	handler commandHandler
	metrics *telemetry.KafkaMetrics
	tracing kafkaTracing
	dlq     *deadLetterPublisher
}

func (p *commandProcessor) processCommand(ctx, fetchCtx context.Context, msg kafkago.Message) error {
	ctx, span := p.tracing.startCommandProcessingSpan(ctx, msg)
	defer span.End()

	created, err := p.handler.Handle(ctx, msg.Value)
	if err != nil {
		recordKafkaSpanError(span, err, "command processing failed")
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if publishErr := p.dlq.publishDeadLetter(ctx, fetchCtx, msg, err); publishErr != nil {
			return publishErr
		}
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
