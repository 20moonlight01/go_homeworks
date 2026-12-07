//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

package finish

import (
	"context"

	"github.com/google/uuid"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
)

type finishUsecase interface {
	Execute(ctx context.Context, id uuid.UUID) (*trip.Trip, error)
}
