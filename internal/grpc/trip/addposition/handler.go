package addposition

import (
	"context"

	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
	"github.com/20moonlight01/go_homeworks/internal/grpc/trip"
)

type Handler struct {
	uc savePositionUsecase
}

func NewHandler(uc savePositionUsecase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) AddPosition(ctx context.Context, req *tripv1.AddPositionRequest) (*tripv1.Position, error) {
	input, err := toRequest(req)
	if err != nil {
		return nil, err
	}
	p, err := h.uc.Execute(ctx, input)
	if err != nil {
		return nil, err
	}
	return trip.PositionToProto(p), nil
}
