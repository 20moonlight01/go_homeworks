package push

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pushv1 "github.com/20moonlight01/go_homeworks/internal/generated/push/v1"
	"github.com/20moonlight01/go_homeworks/internal/infra/retry"
)

type Gateway struct {
	conn    *grpc.ClientConn
	client  pushv1.PushServiceClient
	timeout time.Duration
	retrier *retry.Retrier
}

func NewGateway(addr string, timeout time.Duration, retrier *retry.Retrier) (*Gateway, error) {
	metrics, err := newPushMetricsInterceptor()
	if err != nil {
		return nil, fmt.Errorf("init push gRPC metrics: %w", err)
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
	return &Gateway{conn: conn, client: pushv1.NewPushServiceClient(conn), timeout: timeout, retrier: retrier}, nil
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
	err := g.retrier.Do(ctx, "push.send", func(ctx context.Context) (retry.Decision, error) {
		var headers, trailers metadata.MD
		_, err := g.client.SendPush(ctx, request, grpc.Header(&headers), grpc.Trailer(&trailers))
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
