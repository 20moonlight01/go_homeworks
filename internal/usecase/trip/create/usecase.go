package create

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/20moonlight01/go_homeworks/internal/domain/trip"
)

type Usecase struct {
	repo    tripRepository
	txm     txManager
	logger  *slog.Logger
	metrics metrics
	cache   tripInvalidator
}

func NewUsecase(repo tripRepository, txm txManager, logger *slog.Logger, metrics metrics, cache tripInvalidator) *Usecase {
	return &Usecase{
		repo:    repo,
		txm:     txm,
		logger:  logger,
		metrics: metrics,
		cache:   cache,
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

func (u *Usecase) Execute(ctx context.Context, req Request) (*trip.Trip, error) {
	return u.execute(ctx, req, nil)
}

func (u *Usecase) ExecuteCommand(ctx context.Context, commandID uuid.UUID, req Request) (bool, error) {
	t, err := u.execute(ctx, req, &commandID)
	return t != nil, err
}

func (u *Usecase) execute(ctx context.Context, req Request, commandID *uuid.UUID) (*trip.Trip, error) {
	t, err := trip.NewTrip(
		req.UserId,
		req.DriverId,
		req.StartLatitude,
		req.StartLongitude,
		req.EndLatitude,
		req.EndLongitude,
		req.Price,
	)
	if err != nil {
		return nil, err
	}

	duplicate := false
	err = u.txm.Do(ctx, func(ctx context.Context) error {
		if commandID != nil {
			inserted, err := u.repo.InsertProcessedCommand(ctx, *commandID, t.Id)
			if err != nil {
				return err
			}
			if !inserted {
				duplicate = true
				return nil
			}
		}
		return u.repo.Save(ctx, t)
	})
	if err != nil || duplicate {
		return nil, err
	}

	u.cache.Invalidate(t.Id)
	u.metrics.IncTripsCreated(ctx)

	u.logger.InfoContext(ctx, "trip created", "trip_id", t.Id)

	return t, nil
}
