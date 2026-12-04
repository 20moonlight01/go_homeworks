package push

import (
	"context"
	"strings"

	"go.opentelemetry.io/otel"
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

const pushTelemetryScope = "tripgo-push"

func newPushTracingInterceptor() grpc.UnaryClientInterceptor {
	tracer := otel.Tracer(pushTelemetryScope)
	propagator := otel.GetTextMapPropagator()
	return func(ctx context.Context, method string, req, reply any, conn *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		service, operation := splitPushRPCMethod(method)
		ctx, span := tracer.Start(ctx, strings.TrimPrefix(method, "/"),
			trace.WithSpanKind(trace.SpanKindClient),
			trace.WithAttributes(attribute.String("rpc.system", "grpc"), attribute.String("rpc.service", service), attribute.String(telemetry.RPCMethodAttribute, operation)),
		)
		defer span.End()

		err := invoke(injectOutgoingTraceMetadata(ctx, propagator), method, req, reply, conn, opts...)
		code := status.Code(err)
		span.SetAttributes(attribute.Int(telemetry.GRPCStatusCodeAttribute, int(code)))
		if code != codes.OK {
			span.SetStatus(otelcodes.Error, code.String())
		}
		return err
	}
}

func injectOutgoingTraceMetadata(ctx context.Context, propagator propagation.TextMapPropagator) context.Context {
	carrier := propagation.MapCarrier{}
	propagator.Inject(ctx, carrier)
	if len(carrier) == 0 {
		return ctx
	}
	md, ok := metadata.FromOutgoingContext(ctx)
	if !ok {
		md = metadata.MD{}
	}
	for key, value := range carrier {
		md.Set(key, value)
	}
	return metadata.NewOutgoingContext(ctx, md)
}

func splitPushRPCMethod(fullMethod string) (service, method string) {
	service, method, _ = strings.Cut(strings.TrimPrefix(fullMethod, "/"), "/")
	return service, method
}
