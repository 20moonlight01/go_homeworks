package create_test

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/create"
)

func TestUsecase_ExecuteCommand_Duplicate(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := NewMocktripRepository(ctrl)
	txm := NewMocktxManager(ctrl)
	metrics := NewMockmetrics(ctrl)
	ctx := t.Context()
	txCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	commandID := uuid.New()
	req := create.Request{UserId: uuid.New(), DriverId: uuid.New()}
	txm.EXPECT().Do(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, fn func(context.Context) error) error {
		return fn(txCtx)
	}).Times(2)

	var reservedTripID uuid.UUID
	gomock.InOrder(
		repo.EXPECT().InsertProcessedCommand(txCtx, commandID, gomock.Any()).DoAndReturn(
			func(_ context.Context, _, tripID uuid.UUID) (bool, error) {
				reservedTripID = tripID
				return true, nil
			},
		),
		repo.EXPECT().Save(txCtx, gomock.Any()).DoAndReturn(func(_ context.Context, saved *trip.Trip) error {
			require.Equal(t, reservedTripID, saved.Id)
			return nil
		}),
		repo.EXPECT().InsertProcessedCommand(txCtx, commandID, gomock.Any()).Return(false, nil),
	)
	cache := NewMocktripInvalidator(ctrl)
	cache.EXPECT().Invalidate(gomock.Any()).AnyTimes()
	metrics.EXPECT().IncTripsCreated(ctx)
	uc := create.NewUsecase(repo, txm, slog.New(slog.NewJSONHandler(io.Discard, nil)), metrics, cache)

	created, err := uc.ExecuteCommand(ctx, commandID, req)
	require.NoError(t, err)
	require.True(t, created)

	created, err = uc.ExecuteCommand(ctx, commandID, req)
	require.NoError(t, err)
	require.False(t, created)
}
