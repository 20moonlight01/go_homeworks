package retry

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/goleak"

	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

func TestPolicy_ExponentialDelay(t *testing.T) {
	p := Policy{Initial: 100 * time.Millisecond, Max: 450 * time.Millisecond, Multiplier: 2}
	for i, want := range []time.Duration{100, 200, 400, 450, 450} {
		require.Equal(t, want*time.Millisecond, p.delay(i, 0.5))
	}
}

func TestPolicy_JitterStaysWithinBounds(t *testing.T) {
	p := Policy{Initial: 100 * time.Millisecond, Max: 450 * time.Millisecond, Multiplier: 2, Jitter: 0.2}
	for _, sample := range []float64{0, 0.25, 0.5, 0.75, 1} {
		require.GreaterOrEqual(t, p.delay(1, sample), 160*time.Millisecond)
		require.LessOrEqual(t, p.delay(1, sample), 240*time.Millisecond)
		require.GreaterOrEqual(t, p.delay(5, sample), 360*time.Millisecond)
		require.LessOrEqual(t, p.delay(5, sample), p.Max)
	}
	require.Equal(t, 160*time.Millisecond, p.delay(1, 0))
	require.Equal(t, 240*time.Millisecond, p.delay(1, 1))
}

func TestRetrier_CancelInterruptsBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		stop := time.AfterFunc(20*time.Millisecond, cancel)
		defer stop.Stop()
		started := time.Now()
		calls := 0
		err := newTestRetrier(t).Do(ctx, "test", func(context.Context) (Decision, error) {
			calls++
			return Decision{Retry: true}, errors.New("unavailable")
		})
		require.ErrorIs(t, err, context.Canceled)
		require.Equal(t, 1, calls)
		require.Equal(t, 20*time.Millisecond, time.Since(started))
	})
}

func TestRetrier_DoesNotRepeatPermanentError(t *testing.T) {
	invalid := errors.New("invalid argument")
	calls := 0
	err := newTestRetrier(t).Do(t.Context(), "test", func(context.Context) (Decision, error) {
		calls++
		return Decision{}, invalid
	})
	require.ErrorIs(t, err, invalid)
	require.Equal(t, 1, calls)
}

func newTestRetrier(t *testing.T) *Retrier {
	t.Helper()
	metrics, err := telemetry.NewRetryMetrics(noop.NewMeterProvider().Meter("test"))
	require.NoError(t, err)
	return New(Policy{MaxAttempts: 3, Initial: 100 * time.Millisecond, Max: time.Second, Multiplier: 2},
		slog.New(slog.NewTextHandler(io.Discard, nil)), metrics)
}
