//go:generate mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}

package kafka

import (
	"context"
	"fmt"
	"time"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
)

type messageWriter interface {
	WriteMessages(ctx context.Context, msgs ...kafkago.Message) error
	Close() error
}

type Producer struct {
	writer    messageWriter
	topic     string
	timeout   time.Duration
	telemetry *publishTelemetry
}

func NewProducer(brokers []string, topic string, timeout time.Duration) (*Producer, error) {
	telemetry, err := newPublishTelemetry(otel.Meter(telemetryScope), otel.Tracer(telemetryScope), otel.GetTextMapPropagator())
	if err != nil {
		return nil, err
	}
	return &Producer{writer: newBrokerWriter(brokers, timeout), topic: topic, timeout: timeout, telemetry: telemetry}, nil
}

func (p *Producer) PublishTripCompleted(ctx context.Context, t *trip.Trip) error {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	ctx, span := p.telemetry.start(ctx, p.topic)
	defer span.End()
	start := time.Now()
	msg, err := tripCompletedMessage(p.topic, t)
	if err == nil {
		p.telemetry.inject(ctx, &msg)
		err = p.writer.WriteMessages(ctx, msg)
	}
	p.telemetry.record(ctx, span, p.topic, start, err)
	if err != nil {
		return fmt.Errorf("publish %s: %w", tripCompletedType, err)
	}
	return nil
}

func (p *Producer) Close() error {
	return p.writer.Close()
}

type brokerWriter struct {
	*kafkago.Writer
	transport *kafkago.Transport
}

func newBrokerWriter(brokers []string, timeout time.Duration) *brokerWriter {
	transport := &kafkago.Transport{DialTimeout: timeout}
	return &brokerWriter{
		Writer: &kafkago.Writer{
			Addr:         kafkago.TCP(brokers...),
			Balancer:     &kafkago.Hash{},
			BatchSize:    1,
			MaxAttempts:  1,
			RequiredAcks: kafkago.RequireAll,
			ReadTimeout:  timeout,
			WriteTimeout: timeout,
			Transport:    transport,
		},
		transport: transport,
	}
}

func (w *brokerWriter) Close() error {
	defer w.transport.CloseIdleConnections()
	return w.Writer.Close()
}
