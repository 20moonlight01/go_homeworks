package telemetry

import (
	"context"

	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

func newTelemetryResource(ctx context.Context, serviceName string) (*resource.Resource, error) {
	return resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(serviceName),
			semconv.ServiceNamespace("tripgo"),
			semconv.ServiceVersion("1.0.0"),
		),
		resource.WithFromEnv(),
		resource.WithTelemetrySDK(),
	)
}
