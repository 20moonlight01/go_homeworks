package listpositions

import (
	"context"

	tripv1 "github.com/20moonlight01/go_homeworks/internal/generated/trip/v1"
)

type Handler struct {
	uc listPositionsUsecase
}

func NewHandler(uc listPositionsUsecase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) ListPositions(ctx context.Context, req *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error) {
	id, err := toTripID(req)
	if err != nil {
		return nil, err
	}
	positions, err := h.uc.Execute(ctx, id)
	if err != nil {
		return nil, err
	}
	return toResponse(positions), nil
}
