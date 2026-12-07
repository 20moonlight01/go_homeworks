package middleware

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/20moonlight01/go_homeworks/internal/grpc/domainerror"
)

func Logging(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)
		rpcErr := domainerror.ToStatus(err)
		code := status.Code(rpcErr)
		attrs := requestLogAttrs(info.FullMethod, code, start)
		if err != nil {
			attrs = append(attrs, "error", err.Error())
		}
		level := slog.LevelInfo
		if code == codes.Internal {
			level = slog.LevelError
		}
		logger.Log(ctx, level, "grpc request handled", attrs...)
		return resp, rpcErr
	}
}

func requestLogAttrs(method string, code codes.Code, start time.Time) []any {
	return []any{"method", method, "status", code.String(), "duration_ms", time.Since(start).Milliseconds()}
}
