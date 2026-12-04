package create

import (
	"context"

	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
	"github.com/20moonlight01/go_homeworks/internal/grpc/trip"
)

type Handler struct {
	uc createUsecase
}

func NewHandler(uc createUsecase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) CreateTrip(ctx context.Context, req *tripv1.CreateTripRequest) (*tripv1.Trip, error) {
	input, err := toRequest(req)
	if err != nil {
		return nil, err
	}
	t, err := h.uc.Execute(ctx, input)
	if err != nil {
		return nil, err
	}
	return trip.ToProto(t), nil
}
