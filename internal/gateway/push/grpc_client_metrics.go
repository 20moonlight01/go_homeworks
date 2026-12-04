package push

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"

	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

func newPushMetricsInterceptor() (grpc.UnaryClientInterceptor, error) {
	duration, err := telemetry.NewGRPCClientDurationMetric(otel.Meter(pushTelemetryScope))
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, method string, req, reply any, conn *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		start := time.Now()
		err := invoke(ctx, method, req, reply, conn, opts...)
		_, operation := splitPushRPCMethod(method)
		duration.RecordRPCDuration(ctx, operation, int(status.Code(err)), time.Since(start))
		return err
	}, nil
}
