package kafka

import (
	"errors"
	"testing"
	"time"

	kafkago "github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/require"
)

func TestDeadLetterMessage_PreservesRecord(t *testing.T) {
	originalTime := time.Date(2026, 8, 24, 15, 0, 0, 0, time.UTC)
	original := kafkago.Message{
		Topic: "trip.commands.v1", Partition: 2, Offset: 410,
		Key: []byte{0, 0xff}, Value: []byte{0xff, '{'}, Time: originalTime,
		Headers: []kafkago.Header{
			{Key: "traceparent", Value: []byte("00-11111111111111111111111111111111-2222222222222222-01")},
			{Key: "x-extra", Value: []byte("one")},
			{Key: "x-extra", Value: []byte{0, 0xff}},
		},
	}
	at := time.Date(2026, 8, 24, 18, 1, 0, 0, time.FixedZone("UTC+3", 3*60*60))
	dead := deadLetterMessage("trip.commands.v1.dlq", original, errors.New("invalid command"), at)

	require.Equal(t, "trip.commands.v1.dlq", dead.Topic)
	require.Equal(t, original.Key, dead.Key)
	require.Equal(t, original.Value, dead.Value)
	require.Equal(t, original.Time, dead.Time)
	require.Len(t, dead.Headers, len(original.Headers)+6)
	require.Equal(t, original.Headers, dead.Headers[:len(original.Headers)])
	require.Equal(t, []kafkago.Header{
		{Key: "dlq.reason", Value: []byte("processing_failed")},
		{Key: "dlq.error", Value: []byte("invalid command")},
		{Key: "dlq.original_topic", Value: []byte(original.Topic)},
		{Key: "dlq.original_partition", Value: []byte("2")},
		{Key: "dlq.original_offset", Value: []byte("410")},
		{Key: "dlq.occurred_at", Value: []byte("2026-08-24T15:01:00Z")},
	}, dead.Headers[len(original.Headers):])
}
