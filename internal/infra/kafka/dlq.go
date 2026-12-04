package kafka

import (
	"context"
	"fmt"
	"strconv"
	"time"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"
)

type deadLetterPublisher struct {
	writer    messageWriter
	topic     string
	timeout   time.Duration
	telemetry *brokerPublishTelemetry
}

func newDeadLetterPublisher(brokers []string, topic string, timeout time.Duration) (*deadLetterPublisher, error) {
	telemetry, err := newBrokerPublishTelemetry(otel.Meter(telemetryScope), otel.Tracer(telemetryScope))
	if err != nil {
		return nil, err
	}
	return &deadLetterPublisher{writer: newBrokerWriter(brokers, timeout), topic: topic, timeout: timeout, telemetry: telemetry}, nil
}

func (p *deadLetterPublisher) publish(ctx context.Context, source kafkago.Message, cause error) error {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	ctx, span := p.telemetry.start(ctx, p.topic)
	defer span.End()
	start := time.Now()
	msg := deadLetterMessage(p.topic, source, cause, start)
	err := p.writer.WriteMessages(ctx, msg)
	p.telemetry.record(ctx, span, p.topic, start, err)
	if err != nil {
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
