//go:generate mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}

package kafka

import (
	"context"
	"fmt"
	"time"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

type messageWriter interface {
	WriteMessages(ctx context.Context, msgs ...kafkago.Message) error
	Close() error
}

type Producer struct {
	topic     string
	publisher messagePublisher
}

func NewProducer(brokers []string, topic string, timeout time.Duration) (*Producer, error) {
	metrics, err := telemetry.NewKafkaMetrics(otel.Meter(telemetryScope))
	if err != nil {
		return nil, err
	}
	return &Producer{topic: topic, publisher: messagePublisher{
		writer: newBrokerWriter(brokers, timeout), timeout: timeout, metrics: metrics,
		tracing: newKafkaTracing(), propagatePublishSpan: true,
	}}, nil
}

func (p *Producer) PublishTripCompleted(ctx context.Context, t *trip.Trip) error {
	msg, err := tripCompletedMessage(p.topic, t)
	if err == nil {
		err = p.publisher.publishMessage(ctx, msg)
	}
	p.publisher.metrics.CountEventPublishResult(ctx, tripCompletedType, err)
	if err != nil {
		return fmt.Errorf("publish %s: %w", tripCompletedType, err)
	}
	return nil
}

func (p *Producer) Close() error {
	return p.publisher.writer.Close()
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
