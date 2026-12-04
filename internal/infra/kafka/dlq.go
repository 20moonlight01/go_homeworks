package kafka

import (
	"context"
	"fmt"
	"strconv"
	"time"

	kafkago "github.com/segmentio/kafka-go"
)

type deadLetterPublisher struct {
	topic     string
	publisher messagePublisher
}

func (p *deadLetterPublisher) publishDeadLetter(ctx context.Context, source kafkago.Message, cause error) error {
	msg := deadLetterMessage(p.topic, source, cause, time.Now())
	if err := p.publisher.publishMessage(ctx, msg); err != nil {
		return fmt.Errorf("publish to DLQ: %w", err)
	}
	return nil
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
