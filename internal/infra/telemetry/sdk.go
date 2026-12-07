package telemetry

import (
	"context"
	"fmt"
	"log/slog"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func InitOTLP(ctx context.Context, serviceName string, logger *slog.Logger) (func(context.Context) error, error) {
	res, err := newTelemetryResource(ctx, serviceName)
	if err != nil {
		return nil, fmt.Errorf("create telemetry resource: %w", err)
	}
	expTrace, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("create trace exporter: %w", err)
	}
	expMetric, err := otlpmetrichttp.New(ctx)
	if err != nil {
		_ = expTrace.Shutdown(ctx)
		return nil, fmt.Errorf("create metric exporter: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(expTrace),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{},
	))

	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(expMetric)),
		sdkmetric.WithResource(res),
	)
	otel.SetMeterProvider(mp)

	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		logger.Warn("OTel error", "error", err)
	}))

	return func(ctx context.Context) error {
		errMetrics := mp.Shutdown(ctx)
		errTraces := tp.Shutdown(ctx)
		if errMetrics != nil {
			return fmt.Errorf("metric shutdown: %w", errMetrics)
		}
		if errTraces != nil {
			return fmt.Errorf("trace shutdown: %w", errTraces)
		}
		return nil
	}, nil
}
