//go:build integration

package tripcommands_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	kafkago "github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/20moonlight01/go_homeworks/internal/consumer/tripcommands"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/create"
)

func TestConsumer_SendsBrokenCommandToDLQAndKeepsProcessing(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	topics := newCommandTopics(t, ctx)
	commandID, userID, driverID := uuid.New(), uuid.New(), uuid.New()
	usecase := NewMockcreateUsecase(gomock.NewController(t))
	usecase.EXPECT().ExecuteCommand(gomock.Any(), commandID, create.Request{
		UserId: userID, DriverId: driverID, StartLongitude: 37, EndLatitude: 56,
	}).Return(true, nil)
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	stop := topics.startConsumer(t, ctx, tripcommands.NewHandler(usecase), logger)
	defer stop()

	value, err := json.Marshal(commandJSONFields(commandID, userID, driverID))
	require.NoError(t, err)
	valid := kafkago.Message{Key: []byte(driverID.String()), Value: value}
	broken := kafkago.Message{
		Key: valid.Key, Value: []byte(`{"command_id":`),
		Headers: []kafkago.Header{{Key: "content-type", Value: []byte("application/json")}},
	}
	topics.writeCommands(t, ctx, broken, valid)
	topics.waitForCommittedOffset(t, ctx, 2)
	checkDeadLetter(t, ctx, topics, broken)

	ends, err := topics.client.ListOffsets(ctx, &kafkago.ListOffsetsRequest{Topics: map[string][]kafkago.OffsetRequest{
		topics.dlq: {kafkago.LastOffsetOf(0)},
	}})
	require.NoError(t, err)
	require.Len(t, ends.Topics[topics.dlq], 1)
	require.NoError(t, ends.Topics[topics.dlq][0].Error)
	require.EqualValues(t, 1, ends.Topics[topics.dlq][0].LastOffset)
}

func checkDeadLetter(t *testing.T, ctx context.Context, topics commandTopics, broken kafkago.Message) {
	t.Helper()
	reader := kafkago.NewReader(kafkago.ReaderConfig{
		Brokers: topics.brokers, Topic: topics.dlq, Partition: 0, MaxWait: integrationTimeout,
	})
	defer func() { require.NoError(t, reader.Close()) }()
	ctx, cancel := context.WithTimeout(ctx, integrationTimeout)
	defer cancel()
	dead, err := reader.FetchMessage(ctx)
	require.NoError(t, err)
	require.Equal(t, broken.Key, dead.Key)
	require.Equal(t, broken.Value, dead.Value)
	require.Len(t, dead.Headers, len(broken.Headers)+6)
	require.Equal(t, broken.Headers, dead.Headers[:len(broken.Headers)])
	headers := make(map[string]string, len(dead.Headers))
	for _, header := range dead.Headers {
		headers[header.Key] = string(header.Value)
	}
	require.Len(t, headers, len(broken.Headers)+6)
	require.Equal(t, "processing_failed", headers["dlq.reason"])
	require.Contains(t, headers["dlq.error"], "decode create trip command")
	require.Equal(t, topics.source, headers["dlq.original_topic"])
	require.Equal(t, "0", headers["dlq.original_partition"])
	require.Equal(t, "0", headers["dlq.original_offset"])
	_, err = time.Parse(time.RFC3339Nano, headers["dlq.occurred_at"])
	require.NoError(t, err)
}
