package push

import (
	"context"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func clientTelemetry() (grpc.UnaryClientInterceptor, error) {
	tracer := otel.Tracer("tripgo-push")
	propagator := otel.GetTextMapPropagator()
	duration, err := otel.Meter("tripgo-push").Float64Histogram("rpc.client.duration", metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context, method string, req, reply any, conn *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		start := time.Now()
		name := strings.TrimPrefix(method, "/")
		service, operation, _ := strings.Cut(name, "/")
		methodAttr := attribute.String("rpc.method", operation)
		ctx, span := tracer.Start(ctx, name,
			trace.WithSpanKind(trace.SpanKindClient),
			trace.WithAttributes(attribute.String("rpc.system", "grpc"), attribute.String("rpc.service", service), methodAttr),
		)
		defer span.End()

		carrier := propagation.MapCarrier{}
		propagator.Inject(ctx, carrier)
		if len(carrier) != 0 {
			md, ok := metadata.FromOutgoingContext(ctx)
			if !ok {
				md = metadata.MD{}
			}
			for key, value := range carrier {
				md.Set(key, value)
			}
			ctx = metadata.NewOutgoingContext(ctx, md)
		}

		err := invoke(ctx, method, req, reply, conn, opts...)
		code := status.Code(err)
		statusAttr := attribute.Int("rpc.grpc.status_code", int(code))
		duration.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(methodAttr, statusAttr))
		span.SetAttributes(statusAttr)
		if code != codes.OK {
			span.SetStatus(otelcodes.Error, code.String())
		}
		return err
	}, nil
}
