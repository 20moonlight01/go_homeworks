package kafka

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	kafkago "github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/mock/gomock"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
	"github.com/20moonlight01/go_homeworks/internal/infra/retry"
	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

func TestProducer_PublishTripCompleted(t *testing.T) {
	const topic = "trip.events.v1"
	writer := NewMockmessageWriter(gomock.NewController(t))
	meter := noop.NewMeterProvider().Meter(telemetryScope)
	metrics, err := telemetry.NewKafkaMetrics(meter)
	require.NoError(t, err)
	retryMetrics, err := telemetry.NewRetryMetrics(meter)
	require.NoError(t, err)
	p := &Producer{topic: topic, retrier: retry.New(retry.Policy{MaxAttempts: 1}, slog.Default(), retryMetrics), publisher: messagePublisher{
		writer: writer, timeout: 2 * time.Second, metrics: metrics,
		tracing: newKafkaTracing(), propagatePublishSpan: true,
	}}
	started := time.Date(2026, 8, 24, 15, 0, 0, 0, time.FixedZone("UTC+3", 3*60*60))
	finished := started.Add(18 * time.Minute)
	completed := &trip.Trip{
		Id: uuid.New(), UserId: uuid.New(), DriverId: uuid.New(), Price: 1450,
		Status: trip.StatusCompleted, StartedAt: started, FinishedAt: &finished,
	}
	var msg kafkago.Message
	writer.EXPECT().WriteMessages(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, records ...kafkago.Message) error {
		require.Len(t, records, 1)
		msg = records[0]
		return nil
	})
	require.NoError(t, p.PublishTripCompleted(t.Context(), completed))
	require.Equal(t, topic, msg.Topic)
	require.Equal(t, completed.Id.String(), string(msg.Key))

	headers := make(map[string]string, len(msg.Headers))
	for _, header := range msg.Headers {
		headers[header.Key] = string(header.Value)
	}
	eventID, err := uuid.Parse(headers["event_id"])
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, eventID)
	require.Equal(t, "trip.completed", headers["event_type"])
	require.Equal(t, "application/json", headers["content-type"])

	var body map[string]any
	require.NoError(t, json.Unmarshal(msg.Value, &body))
	occurred, ok := body["occurred_at"].(string)
	require.True(t, ok)
	_, err = time.Parse(time.RFC3339Nano, occurred)
	require.NoError(t, err)
	require.True(t, strings.HasSuffix(occurred, "Z"))
	require.Equal(t, map[string]any{
		"event_id": eventID.String(), "event_type": "trip.completed",
		"trip_id": completed.Id.String(), "user_id": completed.UserId.String(), "driver_id": completed.DriverId.String(),
		"price": float64(1450), "started_at": "2026-08-24T12:00:00Z", "finished_at": "2026-08-24T12:18:00Z", "occurred_at": occurred,
	}, body)
}
