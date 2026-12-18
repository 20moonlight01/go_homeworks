//go:build integration

package tripcommands_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	kafkago "github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/20moonlight01/go_homeworks/internal/consumer/tripcommands"
	"github.com/20moonlight01/go_homeworks/internal/infra/kafka"
	"github.com/20moonlight01/go_homeworks/internal/infra/postgres/transaction"
	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
	"github.com/20moonlight01/go_homeworks/internal/repository/trip"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/create"
)

const integrationTimeout = 2 * time.Second

type noopTripInvalidator struct{}

func (noopTripInvalidator) Invalidate(uuid.UUID) {}

func TestConsumer_CreatesTripInDatabase(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	topics := newCommandTopics(t, ctx)
	dbURL := os.Getenv("DATABASE_URL")
	require.NotEmpty(t, dbURL, "DATABASE_URL must point to a migrated database")
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	commandID, userID, driverID := uuid.New(), uuid.New(), uuid.New()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), integrationTimeout)
		defer cancel()
		_, err := pool.Exec(ctx, "DELETE FROM trips WHERE driver_id = $1", driverID)
		require.NoError(t, err)
	})

	repo := trip.NewRepository(pool, integrationTimeout)
	metrics, err := telemetry.NewMetrics(repo.CountActive)
	require.NoError(t, err)
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	usecase := create.NewUsecase(repo, transaction.NewManager(pool, integrationTimeout), logger, metrics, noopTripInvalidator{})
	stop := topics.startConsumer(t, ctx, tripcommands.NewHandler(usecase), logger)
	defer stop()

	fields := commandJSONFields(commandID, userID, driverID)
	fields["price"] = int64(1450)
	value, err := json.Marshal(fields)
	require.NoError(t, err)
	topics.writeCommands(t, ctx, kafkago.Message{Key: []byte(driverID.String()), Value: value})
	topics.waitForCommittedOffset(t, ctx, 1)

	var price int64
	require.NoError(t, pool.QueryRow(ctx, "SELECT price FROM trips WHERE driver_id = $1 AND user_id = $2", driverID, userID).Scan(&price))
	require.EqualValues(t, 1450, price)
}

type commandTopics struct {
	brokers []string
	client  *kafkago.Client
	source  string
	dlq     string
	group   string
}

func newCommandTopics(t *testing.T, ctx context.Context) commandTopics {
	t.Helper()
	configured := strings.TrimSpace(os.Getenv("BROKER_BROKERS"))
	if configured == "" {
		t.Skip("BROKER_BROKERS is not set; start the Lab 4 environment")
	}
	brokers := strings.Split(configured, ",")
	source := "trip.commands.test." + uuid.NewString()
	topics := commandTopics{
		brokers: brokers, client: &kafkago.Client{Addr: kafkago.TCP(brokers...), Timeout: integrationTimeout},
		source: source, dlq: source + ".dlq", group: "trip-service-test-" + uuid.NewString(),
	}
	for _, topic := range []string{topics.source, topics.dlq} {
		response, err := topics.client.CreateTopics(ctx, &kafkago.CreateTopicsRequest{Topics: []kafkago.TopicConfig{
			{Topic: topic, NumPartitions: 1, ReplicationFactor: 1},
		}})
		require.NoError(t, err)
		require.NoError(t, response.Errors[topic])
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), integrationTimeout)
			defer cancel()
			response, err := topics.client.DeleteTopics(ctx, &kafkago.DeleteTopicsRequest{Topics: []string{topic}})
			require.NoError(t, err)
			require.NoError(t, response.Errors[topic])
		})
	}
	return topics
}

func (topics commandTopics) startConsumer(t *testing.T, ctx context.Context, handler *tripcommands.Handler, logger *slog.Logger) func() {
	t.Helper()
	consumer := kafka.NewConsumer(topics.brokers, topics.group, topics.source, topics.dlq, integrationTimeout, handler, logger)
	fetchCtx, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- consumer.Run(fetchCtx, ctx) }()
	return func() {
		stop()
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-ctx.Done():
			t.Error("consumer did not stop")
		}
	}
}

func (topics commandTopics) writeCommands(t *testing.T, ctx context.Context, messages ...kafkago.Message) {
	t.Helper()
	writer := &kafkago.Writer{
		Addr: topics.client.Addr, Topic: topics.source, BatchSize: 1,
		RequiredAcks: kafkago.RequireAll, WriteTimeout: integrationTimeout,
	}
	defer func() { require.NoError(t, writer.Close()) }()
	require.NoError(t, writer.WriteMessages(ctx, messages...))
}

func (topics commandTopics) waitForCommittedOffset(t *testing.T, ctx context.Context, offset int64) {
	t.Helper()
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		response, err := topics.client.OffsetFetch(ctx, &kafkago.OffsetFetchRequest{
			GroupID: topics.group, Topics: map[string][]int{topics.source: {0}},
		})
		require.NoError(c, err)
		require.NoError(c, response.Error)
		require.Len(c, response.Topics[topics.source], 1)
		partition := response.Topics[topics.source][0]
		require.NoError(c, partition.Error)
		require.Equal(c, offset, partition.CommittedOffset)
	}, 20*time.Second, 100*time.Millisecond)
}
