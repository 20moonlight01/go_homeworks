package get

import (
	"context"

	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
	"github.com/20moonlight01/go_homeworks/internal/grpc/trip"
)

type Handler struct {
	uc getUsecase
}

func NewHandler(uc getUsecase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) GetTrip(ctx context.Context, req *tripv1.GetTripRequest) (*tripv1.Trip, error) {
	id, err := toTripID(req)
	if err != nil {
		return nil, err
	}
	t, err := h.uc.Execute(ctx, id)
	if err != nil {
		return nil, err
	}
	return trip.ToProto(t), nil
}
