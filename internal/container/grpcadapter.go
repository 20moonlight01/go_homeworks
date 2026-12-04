package container

import (
	"context"

	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
	"github.com/20moonlight01/go_homeworks/internal/grpc/trip/addposition"
	"github.com/20moonlight01/go_homeworks/internal/grpc/trip/create"
	"github.com/20moonlight01/go_homeworks/internal/grpc/trip/finish"
	"github.com/20moonlight01/go_homeworks/internal/grpc/trip/get"
	"github.com/20moonlight01/go_homeworks/internal/grpc/trip/listpositions"
)

type grpcAdapter struct {
	tripv1.UnimplementedTripServiceServer
	create        *create.Handler
	get           *get.Handler
	finish        *finish.Handler
	addPosition   *addposition.Handler
	listPositions *listpositions.Handler
}

func (a *grpcAdapter) CreateTrip(ctx context.Context, req *tripv1.CreateTripRequest) (*tripv1.Trip, error) {
	return a.create.CreateTrip(ctx, req)
}

func (a *grpcAdapter) GetTrip(ctx context.Context, req *tripv1.GetTripRequest) (*tripv1.Trip, error) {
	return a.get.GetTrip(ctx, req)
}

func (a *grpcAdapter) FinishTrip(ctx context.Context, req *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
	return a.finish.FinishTrip(ctx, req)
}

func (a *grpcAdapter) AddPosition(ctx context.Context, req *tripv1.AddPositionRequest) (*tripv1.Position, error) {
	return a.addPosition.AddPosition(ctx, req)
}

func (a *grpcAdapter) ListPositions(ctx context.Context, req *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error) {
	return a.listPositions.ListPositions(ctx, req)
}
