//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

package listpositions

import (
	"context"

	"github.com/google/uuid"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
)

type listPositionsUsecase interface {
	Execute(ctx context.Context, id uuid.UUID) ([]*trip.Position, error)
}
