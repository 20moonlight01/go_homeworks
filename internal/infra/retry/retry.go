package retry

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"log/slog"
	"math"
	"time"

	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

type Policy struct {
	MaxAttempts int
	Initial     time.Duration
	Max         time.Duration
	Multiplier  float64
	Jitter      float64
}

func (p Policy) delay(index int, random float64) time.Duration {
	base := min(float64(p.Initial)*math.Pow(p.Multiplier, float64(index)), float64(p.Max))
	delay := base * (1 + p.Jitter*(2*random-1))
	if delay >= float64(p.Max) {
		return p.Max
	}
	return time.Duration(delay)
}

type Decision struct {
	Retry bool
	After *time.Duration
}

type Retrier struct {
	policy  Policy
	logger  *slog.Logger
	metrics *telemetry.RetryMetrics
}

func New(policy Policy, logger *slog.Logger, metrics *telemetry.RetryMetrics) *Retrier {
	return &Retrier{policy: policy, logger: logger, metrics: metrics}
}

func (r *Retrier) Do(ctx context.Context, operation string, attempt func(context.Context) (Decision, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	for n := 1; ; n++ {
		decision, err := attempt(ctx)
		if err == nil {
			r.metrics.RecordOutcome(ctx, operation, telemetry.RetrySuccess)
			return nil
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return r.budgetError(ctx, operation, ctxErr)
		}
		if !decision.Retry {
			return err
		}
		if n >= r.policy.MaxAttempts {
			r.metrics.RecordOutcome(ctx, operation, telemetry.RetryExhausted)
			return err
		}

		delay := time.Duration(0)
		if decision.After != nil {
			delay = *decision.After
		} else {
			delay = r.policy.delay(n-1, jitterSample())
		}
		if deadline, ok := ctx.Deadline(); ok && delay >= time.Until(deadline) {
			r.metrics.RecordOutcome(ctx, operation, telemetry.RetryExhausted)
			return err
		}
		if err := wait(ctx, delay); err != nil {
			return r.budgetError(ctx, operation, err)
		}
		r.metrics.RecordOutcome(ctx, operation, telemetry.RetryAttempt)
		r.logger.WarnContext(ctx, "retrying outgoing request", "operation", operation, "attempt", n+1, "delay", delay.String(), "error", err)
	}
}

func (r *Retrier) budgetError(ctx context.Context, operation string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		r.metrics.RecordOutcome(ctx, operation, telemetry.RetryExhausted)
	}
	return err
}

func jitterSample() float64 {
	var buf [8]byte
	_, _ = rand.Read(buf[:])
	return float64(binary.BigEndian.Uint64(buf[:])>>11) / (1 << 53)
}

func wait(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}
