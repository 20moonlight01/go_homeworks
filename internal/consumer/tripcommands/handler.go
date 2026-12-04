package tripcommands

import (
	"context"
	"encoding/json"
	"fmt"
)

type Handler struct {
	create createUsecase
}

func NewHandler(create createUsecase) *Handler {
	return &Handler{create: create}
}

func (h *Handler) Handle(ctx context.Context, value []byte) (bool, error) {
	var cmd createTripCommand
	if err := json.Unmarshal(value, &cmd); err != nil {
		return false, fmt.Errorf("decode create trip command: %w", err)
	}
	if err := validate(cmd); err != nil {
		return false, err
	}
	return h.create.ExecuteCommand(ctx, cmd.CommandID, toRequest(cmd))
}
