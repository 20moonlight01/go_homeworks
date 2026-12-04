package grpc

import (
	"fmt"
	"log/slog"

	"go.opentelemetry.io/otel"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
	"github.com/20moonlight01/go_homeworks/internal/grpc/middleware"
)

func NewServer(logger *slog.Logger, tripService tripv1.TripServiceServer) (*grpc.Server, error) {
	metrics, err := middleware.UnaryServerMetrics(otel.Meter("tripgo-grpc"))
	if err != nil {
		return nil, fmt.Errorf("init grpc metrics: %w", err)
	}
	srv := grpc.NewServer(grpc.ChainUnaryInterceptor(
		middleware.Recover(logger),
		middleware.UnaryServerTracing(otel.Tracer("tripgo-grpc"), otel.GetTextMapPropagator()),
		middleware.Logging(logger),
		metrics,
	))
	tripv1.RegisterTripServiceServer(srv, tripService)

	healthServer := health.NewServer()
	healthServer.SetServingStatus(tripv1.TripService_ServiceDesc.ServiceName, healthv1.HealthCheckResponse_SERVING)
	healthv1.RegisterHealthServer(srv, healthServer)
	reflection.Register(srv)
	return srv, nil
}
