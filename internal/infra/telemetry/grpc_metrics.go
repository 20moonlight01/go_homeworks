package telemetry

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const (
	RPCMethodAttribute      = "rpc.method"
	GRPCStatusCodeAttribute = "rpc.grpc.status_code"
)

type GRPCDurationMetric struct {
	duration metric.Float64Histogram
}

func NewGRPCServerDurationMetric(meter metric.Meter) (*GRPCDurationMetric, error) {
	return newGRPCDurationMetric(meter, "rpc.server.duration")
}

func NewGRPCClientDurationMetric(meter metric.Meter) (*GRPCDurationMetric, error) {
	return newGRPCDurationMetric(meter, "rpc.client.duration")
}

func newGRPCDurationMetric(meter metric.Meter, name string) (*GRPCDurationMetric, error) {
	duration, err := meter.Float64Histogram(name, metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}
	return &GRPCDurationMetric{duration: duration}, nil
}

func (m *GRPCDurationMetric) RecordRPCDuration(ctx context.Context, method string, statusCode int, elapsed time.Duration) {
	m.duration.Record(ctx, elapsed.Seconds(), metric.WithAttributes(
		attribute.String(RPCMethodAttribute, method), attribute.Int(GRPCStatusCodeAttribute, statusCode),
	))
}
