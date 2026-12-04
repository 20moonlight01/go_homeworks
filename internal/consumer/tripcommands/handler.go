package tripcommands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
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
		return false, safeDecodeError(err)
	}
	if err := validate(cmd); err != nil {
		return false, err
	}
	return h.create.ExecuteCommand(ctx, cmd.CommandID, toRequest(cmd))
}

func safeDecodeError(err error) error {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	var timestampErr *time.ParseError
	switch {
	case errors.As(err, &syntaxErr):
		return fmt.Errorf("decode create trip command: invalid JSON at byte %d", syntaxErr.Offset)
	case errors.As(err, &typeErr) && typeErr.Field != "":
		return fmt.Errorf("decode create trip command: invalid value type for %s", typeErr.Field)
	case errors.As(err, &timestampErr):
		return errors.New("decode create trip command: invalid issued_at timestamp")
	default:
		return errors.New("decode create trip command: invalid JSON or field value")
	}
}
