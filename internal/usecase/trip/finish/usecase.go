package finish

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
)

type Usecase struct {
	repo      tripRepository
	txm       txManager
	publisher tripCompletedPublisher
	logger    *slog.Logger
	metrics   metrics
	cache     tripInvalidator
}

func NewUsecase(repo tripRepository, txm txManager, publisher tripCompletedPublisher, logger *slog.Logger, metrics metrics, cache tripInvalidator) *Usecase {
	return &Usecase{
		repo:      repo,
		txm:       txm,
		publisher: publisher,
		logger:    logger,
		metrics:   metrics,
		cache:     cache,
	}
}

type Request struct {
	UserId         uuid.UUID
	DriverId       uuid.UUID
	StartLatitude  float64
	StartLongitude float64
	EndLatitude    float64
	EndLongitude   float64
	Price          int64
}

func (u *Usecase) Execute(ctx context.Context, id uuid.UUID) (*trip.Trip, error) {
	var result *trip.Trip

	err := u.txm.Do(ctx, func(ctx context.Context) error {
		t, err := u.repo.GetByIDForUpdate(ctx, id)
		if err != nil {
			return err
		}

		prevStatus := t.Status

		if err := t.Finish(time.Now().UTC()); err != nil {
			return err
		}

		if err := u.repo.SaveFinished(ctx, t, prevStatus); err != nil {
			return err
		}

		result = t
		return nil
	})
	if err != nil {
		return nil, err
	}

	u.cache.Invalidate(result.Id)
	u.metrics.IncTripsCompleted(ctx)

	u.logger.InfoContext(ctx, "trip finished", "trip_id", result.Id)

	if err := u.publisher.PublishTripCompleted(ctx, result); err != nil {
		u.logger.ErrorContext(ctx, "publish trip completed event failed", "trip_id", result.Id, "error", err)
	}

	return result, nil
}
