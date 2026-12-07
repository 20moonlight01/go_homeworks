package kafka

import (
	"context"

	kafkago "github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel/metric"

	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

func (c *Consumer) registerConsumerLag(meter metric.Meter) (func(), error) {
	transport := &kafkago.Transport{DialTimeout: c.timeout}
	client := &kafkago.Client{Addr: kafkago.TCP(c.brokers...), Transport: transport}
	registration, err := telemetry.RegisterConsumerLagGauge(meter, func(ctx context.Context) (int64, bool) {
		ctx, cancel := context.WithTimeout(ctx, c.timeout)
		defer cancel()
		return fetchConsumerGroupLag(ctx, client, c.group, c.topic)
	})
	if err != nil {
		return nil, err
	}
	return func() {
		_ = registration.Unregister()
		transport.CloseIdleConnections()
	}, nil
}

func fetchConsumerGroupLag(ctx context.Context, client *kafkago.Client, group, topic string) (int64, bool) {
	meta, err := client.Metadata(ctx, &kafkago.MetadataRequest{Topics: []string{topic}})
	if err != nil || len(meta.Topics) != 1 || meta.Topics[0].Error != nil || len(meta.Topics[0].Partitions) == 0 {
		return 0, false
	}
	partitions := make([]int, 0, len(meta.Topics[0].Partitions))
	first := make([]kafkago.OffsetRequest, 0, len(meta.Topics[0].Partitions))
	last := make([]kafkago.OffsetRequest, 0, len(meta.Topics[0].Partitions))
	for _, part := range meta.Topics[0].Partitions {
		partitions = append(partitions, part.ID)
		first = append(first, kafkago.FirstOffsetOf(part.ID))
		last = append(last, kafkago.LastOffsetOf(part.ID))
	}
	commits, err := client.OffsetFetch(ctx, &kafkago.OffsetFetchRequest{GroupID: group, Topics: map[string][]int{topic: partitions}})
	if err != nil || commits.Error != nil {
		return 0, false
	}
	starts, err := client.ListOffsets(ctx, &kafkago.ListOffsetsRequest{Topics: map[string][]kafkago.OffsetRequest{topic: first}})
	if err != nil || len(starts.Topics[topic]) != len(partitions) {
		return 0, false
	}
	ends, err := client.ListOffsets(ctx, &kafkago.ListOffsetsRequest{Topics: map[string][]kafkago.OffsetRequest{topic: last}})
	if err != nil || len(ends.Topics[topic]) != len(partitions) {
		return 0, false
	}
	return calculateConsumerLag(starts.Topics[topic], ends.Topics[topic], commits.Topics[topic])
}

func calculateConsumerLag(starts, ends []kafkago.PartitionOffsets, commits []kafkago.OffsetFetchPartition) (int64, bool) {
	first := make(map[int]int64, len(starts))
	for _, part := range starts {
		if part.Error != nil || part.FirstOffset < 0 {
			return 0, false
		}
		first[part.Partition] = part.FirstOffset
	}
	committed := make(map[int]int64, len(commits))
	for _, part := range commits {
		if part.Error != nil {
			return 0, false
		}
		committed[part.Partition] = part.CommittedOffset
	}
	var lag int64
	for _, part := range ends {
		start, ok := first[part.Partition]
		if !ok || part.Error != nil || part.LastOffset < start {
			return 0, false
		}
		lag += max(0, part.LastOffset-max(start, committed[part.Partition]))
	}
	return lag, true
}
