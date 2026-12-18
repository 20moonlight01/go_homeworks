//go:generate mockgen -source ../../../../infra/cache/contract.go -destination cache_mocks_test.go -package ${GOPACKAGE}

package save_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/mock/gomock"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
	"github.com/20moonlight01/go_homeworks/internal/infra/cache"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/position/save"
)

func TestUsecase_InvalidatesTripAfterSavingPosition(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		ctrl := gomock.NewController(t)
		reader := NewMocktripReader(ctrl)
		repo := NewMockpositionRepository(ctrl)
		txm := NewMocktxManager(ctrl)
		metrics := NewMockmetrics(ctrl)
		canceller := NewMockpositionCanceller(ctrl)
		tripCache, err := cache.New(reader, time.Minute, time.Second, 1, 1, noop.NewMeterProvider().Meter("test"))
		require.NoError(t, err)

		id := uuid.New()
		at := time.Now().UTC()
		before := &trip.Trip{Id: id, Status: trip.StatusActive}
		after := &trip.Trip{Id: id, Status: trip.StatusActive, LastPositionAt: &at}
		gomock.InOrder(
			reader.EXPECT().GetByID(gomock.Any(), id).Return(before, nil),
			repo.EXPECT().SavePosition(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, p *trip.Position) (*trip.Position, error) {
				return p, nil
			}),
			reader.EXPECT().GetByID(gomock.Any(), id).Return(after, nil),
		)
		txm.EXPECT().Do(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			err := fn(ctx)
			require.EqualValues(t, 1, tripCache.Size())
			return err
		})
		canceller.EXPECT().Cancel(id)
		metrics.EXPECT().IncPositionsSaved(ctx)

		got, err := tripCache.GetByID(ctx, id)
		require.NoError(t, err)
		require.Nil(t, got.LastPositionAt)
		uc := save.NewUsecase(repo, txm, slog.New(slog.NewTextHandler(io.Discard, nil)), metrics, canceller, tripCache)
		_, err = uc.Execute(ctx, save.Request{TripId: id, RecordedAt: at})
		require.NoError(t, err)

		got, err = tripCache.GetByID(ctx, id)
		require.NoError(t, err)
		require.Equal(t, after, got)
	})
}
