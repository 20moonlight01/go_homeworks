package finish

import (
	"context"

	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
	"github.com/20moonlight01/go_homeworks/internal/grpc/trip"
)

type Handler struct {
	uc finishUsecase
}

func NewHandler(uc finishUsecase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) FinishTrip(ctx context.Context, req *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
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
