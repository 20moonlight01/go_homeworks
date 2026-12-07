package push

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pushv1 "github.com/20moonlight01/go_homeworks/internal/generated/push/v1"
)

type Gateway struct {
	conn    *grpc.ClientConn
	client  pushv1.PushServiceClient
	timeout time.Duration
}

func NewGateway(addr string, timeout time.Duration) (*Gateway, error) {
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
	return &Gateway{conn: conn, client: pushv1.NewPushServiceClient(conn), timeout: timeout}, nil
}

func (g *Gateway) RequestPosition(ctx context.Context, tripId, driverId uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()

	_, err := g.client.SendPush(ctx, &pushv1.SendPushRequest{
		RequestId:   uuid.NewString(),
		RecipientId: driverId.String(),
		Kind:        pushv1.PushKind_PUSH_KIND_REQUEST_POSITION,
		Data:        map[string]string{"trip_id": tripId.String()},
	})
	if err != nil {
		return fmt.Errorf("request position from push service: %w", err)
	}
	return nil
}

func (g *Gateway) Close() error {
	return g.conn.Close()
}
