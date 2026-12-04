//go:generate mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test

package tripcommands

import (
	"context"

	"github.com/google/uuid"

	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/create"
)

type createUsecase interface {
	ExecuteCommand(ctx context.Context, commandID uuid.UUID, req create.Request) (bool, error)
}
