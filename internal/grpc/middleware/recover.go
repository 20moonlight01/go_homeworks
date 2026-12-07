package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"

	"github.com/20moonlight01/go_homeworks/internal/grpc/domainerror"
)

type spanHolderKey struct{}

func Recover(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		start := time.Now()
		var spanCtx trace.SpanContext
		ctx = context.WithValue(ctx, spanHolderKey{}, &spanCtx)

		defer func() {
			if p := recover(); p != nil {
				logCtx := ctx
				if spanCtx.IsValid() {
					logCtx = trace.ContextWithSpanContext(logCtx, spanCtx)
				}
				attrs := append(requestLogAttrs(info.FullMethod, codes.Internal, start),
					"panic", p, "stack", string(debug.Stack()),
				)
				logger.ErrorContext(logCtx, "PANIC recovered", attrs...)
				resp = nil
				err = domainerror.ToStatus(fmt.Errorf("panic: %v", p))
			}
		}()

		return handler(ctx, req)
	}
}
