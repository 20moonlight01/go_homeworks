package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel"

	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

type commandHandler interface {
	Handle(ctx context.Context, value []byte) (bool, error)
}

type Consumer struct {
	brokers  []string
	group    string
	topic    string
	dlqTopic string
	timeout  time.Duration
	handler  commandHandler
	logger   *slog.Logger
}

func NewConsumer(brokers []string, group, topic, dlqTopic string, timeout time.Duration, handler commandHandler, logger *slog.Logger) *Consumer {
	return &Consumer{brokers: brokers, group: group, topic: topic, dlqTopic: dlqTopic, timeout: timeout, handler: handler, logger: logger}
}

func (c *Consumer) Run(ctx, drainCtx context.Context) error {
	meter := otel.Meter(telemetryScope)
	metrics, err := telemetry.NewKafkaMetrics(meter)
	if err != nil {
		return fmt.Errorf("init Kafka command metrics: %w", err)
	}
	closeLag, err := c.registerConsumerLag(meter)
	if err != nil {
		return fmt.Errorf("register consumer lag: %w", err)
	}
	defer closeLag()

	tracing := newKafkaTracing()
	dlqWriter := newBrokerWriter(c.brokers, c.timeout)
	defer func() {
		if err := dlqWriter.Close(); err != nil {
			c.logger.WarnContext(drainCtx, "close DLQ writer failed", "error", err)
		}
	}()
	dlq := &deadLetterPublisher{topic: c.dlqTopic, logger: c.logger, publisher: messagePublisher{
		writer: dlqWriter, timeout: c.timeout, metrics: metrics, tracing: tracing,
	}}
	processor := &commandProcessor{handler: c.handler, metrics: metrics, tracing: tracing, dlq: dlq}

	dialer := &kafkago.Dialer{Timeout: c.timeout}
	group, err := kafkago.NewConsumerGroup(kafkago.ConsumerGroupConfig{
		ID: c.group, Brokers: c.brokers, Topics: []string{c.topic}, Dialer: dialer,
		StartOffset: kafkago.FirstOffset, Timeout: c.timeout,
	})
	if err != nil {
		return fmt.Errorf("init consumer group: %w", err)
	}
	c.logger.InfoContext(ctx, "trip commands consumer started", "group", c.group, "topic", c.topic)
	defer func() {
		if err := group.Close(); err != nil {
			c.logger.WarnContext(drainCtx, "close consumer group failed", "error", err)
		}
		c.logger.InfoContext(drainCtx, "trip commands consumer stopped", "group", c.group)
	}()

	for ctx.Err() == nil {
		generation, err := group.Next(ctx)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, kafkago.ErrGroupClosed) {
				break
			}
			c.logger.WarnContext(ctx, "join consumer generation failed", "group", c.group, "error", err)
			continue
		}
		generation.Start(func(genCtx context.Context) {
			c.runGeneration(ctx, drainCtx, genCtx, generation, dialer, processor)
		})
	}
	return nil
}

func (c *Consumer) runGeneration(ctx, drainCtx, genCtx context.Context, generation *kafkago.Generation, dialer *kafkago.Dialer, processor *commandProcessor) {
	if genCtx.Err() != nil || ctx.Err() != nil {
		return
	}
	fetchCtx, stop := context.WithCancel(ctx)
	defer stop()
	stopOnRebalance := context.AfterFunc(genCtx, stop)
	defer stopOnRebalance()

	assignments := generation.Assignments[c.topic]
	if len(assignments) == 0 {
		<-fetchCtx.Done()
		return
	}

	var workers sync.WaitGroup
	for _, assignment := range assignments {
		workers.Go(func() {
			if err := c.runPartition(fetchCtx, drainCtx, generation, assignment, dialer, processor); err != nil {
				c.logger.WarnContext(drainCtx, "consumer partition interrupted", "topic", c.topic, "partition", assignment.ID, "error", err)
				stop()
			}
		})
	}
	workers.Wait()
}

func (c *Consumer) runPartition(ctx, drainCtx context.Context, generation *kafkago.Generation, assignment kafkago.PartitionAssignment, dialer *kafkago.Dialer, processor *commandProcessor) error {
	reader := kafkago.NewReader(kafkago.ReaderConfig{
		Brokers: c.brokers, Topic: c.topic, Partition: assignment.ID, Dialer: dialer,
		QueueCapacity: 1, MaxWait: c.timeout, ReadBatchTimeout: c.timeout, ReadLagInterval: -1,
	})
	defer func() { _ = reader.Close() }()
	if err := reader.SetOffset(assignment.Offset); err != nil {
		return fmt.Errorf("set partition offset: %w", err)
	}

	for ctx.Err() == nil {
		msg, err := reader.FetchMessage(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return fmt.Errorf("fetch command: %w", err)
		}
		if err := processor.processCommand(drainCtx, ctx, msg); err != nil {
			if ctx.Err() != nil || drainCtx.Err() != nil {
				return nil
			}
			return err
		}
		if drainCtx.Err() != nil {
			return nil
		}
		if err := generation.CommitOffsets(map[string]map[int]int64{c.topic: {msg.Partition: msg.Offset + 1}}); err != nil {
			return fmt.Errorf("commit next offset after %d: %w", msg.Offset, err)
		}
	}
	return nil
}
