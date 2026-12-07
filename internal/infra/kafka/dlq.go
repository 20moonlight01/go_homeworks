package kafka

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	kafkago "github.com/segmentio/kafka-go"
)

type deadLetterPublisher struct {
	topic     string
	publisher messagePublisher
	logger    *slog.Logger
}

func (p *deadLetterPublisher) publishDeadLetter(ctx, fetchCtx context.Context, source kafkago.Message, cause error) error {
	msg := deadLetterMessage(p.topic, source, cause, time.Now())
	logger := p.logger.With("topic", source.Topic, "partition", source.Partition, "offset", source.Offset, "dlq_topic", p.topic)
	if err := p.publisher.publishMessage(ctx, msg); err != nil {
		logger.WarnContext(ctx, "send trip command to DLQ failed; offset not committed", "error", err)
		if err := p.retryPublish(ctx, fetchCtx, msg); err != nil {
			return err
		}
	}
	logger.ErrorContext(ctx, "trip command sent to DLQ", "error", cause)
	return nil
}

func (p *deadLetterPublisher) retryPublish(ctx, fetchCtx context.Context, msg kafkago.Message) error {
	retryCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stopOnFetchCancel := context.AfterFunc(fetchCtx, cancel)
	defer stopOnFetchCancel()

	timer := time.NewTimer(p.publisher.timeout)
	defer timer.Stop()
	for {
		select {
		case <-retryCtx.Done():
			return retryCtx.Err()
		case <-timer.C:
			if err := fetchCtx.Err(); err != nil {
				return err
			}
			if err := retryCtx.Err(); err != nil {
				return err
			}
			if err := p.publisher.publishMessage(retryCtx, msg); err == nil {
				return nil
			}
			timer.Reset(p.publisher.timeout)
		}
	}
}

func deadLetterMessage(topic string, source kafkago.Message, cause error, at time.Time) kafkago.Message {
	original := source.Headers
	headers := make([]kafkago.Header, 0, len(original)+6)
	headers = append(headers, original...)
	headers = append(headers,
		kafkago.Header{Key: "dlq.reason", Value: []byte("processing_failed")},
		kafkago.Header{Key: "dlq.error", Value: []byte(cause.Error())},
		kafkago.Header{Key: "dlq.original_topic", Value: []byte(source.Topic)},
		kafkago.Header{Key: "dlq.original_partition", Value: []byte(strconv.Itoa(source.Partition))},
		kafkago.Header{Key: "dlq.original_offset", Value: []byte(strconv.FormatInt(source.Offset, 10))},
		kafkago.Header{Key: "dlq.occurred_at", Value: []byte(at.UTC().Format(time.RFC3339Nano))},
	)
	return kafkago.Message{Topic: topic, Key: source.Key, Value: source.Value, Headers: headers, Time: source.Time}
}
