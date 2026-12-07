//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

package addposition

import (
	"context"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/position/save"
)

type savePositionUsecase interface {
	Execute(ctx context.Context, req save.Request) (*trip.Position, error)
}
