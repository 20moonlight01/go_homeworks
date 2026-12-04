package middleware

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/20moonlight01/go_homeworks/internal/grpc/domainerror"
	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

func UnaryServerMetrics(meter metric.Meter) (grpc.UnaryServerInterceptor, error) {
	duration, err := telemetry.NewGRPCServerDurationMetric(meter)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		_, method := rpcName(info.FullMethod)
		code := codes.Internal
		defer func() {
			duration.RecordRPCDuration(ctx, method, int(code), time.Since(start))
		}()

		resp, err := handler(ctx, req)
		code = status.Code(domainerror.ToStatus(err))
		return resp, err
	}, nil
}
