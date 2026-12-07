package middleware

import (
	"context"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

func UnaryServerTracing(tracer trace.Tracer, propagator propagation.TextMapPropagator) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		md, _ := metadata.FromIncomingContext(ctx)
		carrier := make(propagation.MapCarrier, len(md))
		for key, values := range md {
			carrier[key] = strings.Join(values, ",")
		}
		ctx = propagator.Extract(ctx, carrier)
		service, method := rpcName(info.FullMethod)
		ctx, span := tracer.Start(ctx, strings.TrimPrefix(info.FullMethod, "/"),
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(attribute.String("rpc.system", "grpc"), attribute.String("rpc.service", service), attribute.String(telemetry.RPCMethodAttribute, method)),
		)
		defer span.End()
		if holder, ok := ctx.Value(spanHolderKey{}).(*trace.SpanContext); ok {
			*holder = span.SpanContext()
		}

		code := codes.Internal
		defer func() {
			span.SetAttributes(attribute.Int(telemetry.GRPCStatusCodeAttribute, int(code)))
			if code != codes.OK {
				span.SetStatus(otelcodes.Error, code.String())
			}
		}()

		resp, err := handler(ctx, req)
		code = status.Code(err)
		return resp, err
	}
}

func rpcName(fullMethod string) (service, method string) {
	service, method, _ = strings.Cut(strings.TrimPrefix(fullMethod, "/"), "/")
	return service, method
}
