package push

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pushv1 "github.com/20moonlight01/go_homeworks/internal/generated/push/v1"
	"github.com/20moonlight01/go_homeworks/internal/infra/ratelimit"
	"github.com/20moonlight01/go_homeworks/internal/infra/retry"
	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

const sendOperation = "push.send"

type Gateway struct {
	conn         *grpc.ClientConn
	client       pushv1.PushServiceClient
	timeout      time.Duration
	retrier      *retry.Retrier
	limiter      *ratelimit.Bucket
	limitMetrics *telemetry.RateLimitMetrics
	logger       *slog.Logger
}

func NewGateway(addr string, timeout time.Duration, retrier *retry.Retrier, limiter *ratelimit.Bucket, logger *slog.Logger) (*Gateway, error) {
	metrics, err := newPushMetricsInterceptor()
	if err != nil {
		return nil, fmt.Errorf("init push gRPC metrics: %w", err)
	}
	limitMetrics, err := telemetry.NewRateLimitMetrics(otel.Meter(pushTelemetryScope))
	if err != nil {
		return nil, fmt.Errorf("init push rate limit metrics: %w", err)
	}

	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDisableServiceConfig(),
		grpc.WithDisableRetry(),
		grpc.WithChainUnaryInterceptor(newPushTracingInterceptor(), metrics),
	)
	if err != nil {
		return nil, fmt.Errorf("create push grpc client: %w", err)
	}
	return &Gateway{
		conn: conn, client: pushv1.NewPushServiceClient(conn), timeout: timeout,
		retrier: retrier, limiter: limiter, limitMetrics: limitMetrics, logger: logger,
	}, nil
}

func (g *Gateway) RequestPosition(ctx context.Context, tripId, driverId uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()

	request := &pushv1.SendPushRequest{
		RequestId:   uuid.NewString(),
		RecipientId: driverId.String(),
		Kind:        pushv1.PushKind_PUSH_KIND_REQUEST_POSITION,
		Data:        map[string]string{"trip_id": tripId.String()},
	}
	err := g.retrier.Do(ctx, sendOperation, func(ctx context.Context) (retry.Decision, error) {
		waitStarted := time.Now()
		throttled, err := g.limiter.Wait(ctx)
		if err == nil || throttled {
			g.limitMetrics.RecordDecision(ctx, sendOperation, throttled)
		}
		if throttled {
			result := "token_acquired"
			if err != nil {
				result = "interrupted"
			}
			g.logger.WarnContext(ctx, "push rate limiter throttled request",
				"operation", sendOperation, "wait_ms", time.Since(waitStarted).Milliseconds(), "result", result,
			)
		}
		if err != nil {
			return retry.Decision{}, err
		}

		var headers, trailers metadata.MD
		_, err = g.client.SendPush(ctx, request, grpc.Header(&headers), grpc.Trailer(&trailers))
		return pushRetryDecision(err, headers, trailers), err
	})
	if err != nil {
		if err == context.Canceled || err == context.DeadlineExceeded {
			err = status.FromContextError(err).Err()
		}
		return fmt.Errorf("request position from push service: %w", err)
	}
	return nil
}

func (g *Gateway) Close() error {
	return g.conn.Close()
}
