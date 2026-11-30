package container

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"

	"github.com/20moonlight01/go_homeworks/internal/config"
	domain "github.com/20moonlight01/go_homeworks/internal/domain/trip"
	api "github.com/20moonlight01/go_homeworks/internal/generated"
	"github.com/20moonlight01/go_homeworks/internal/http/domainerror"
	"github.com/20moonlight01/go_homeworks/internal/http/middleware"
	httpService "github.com/20moonlight01/go_homeworks/internal/http/service"
	httpCreate "github.com/20moonlight01/go_homeworks/internal/http/trip/create"
	httpFinish "github.com/20moonlight01/go_homeworks/internal/http/trip/finish"
	httpGet "github.com/20moonlight01/go_homeworks/internal/http/trip/get"
	"github.com/20moonlight01/go_homeworks/internal/infra/postgres"
	"github.com/20moonlight01/go_homeworks/internal/infra/postgres/transaction"
	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
	"github.com/20moonlight01/go_homeworks/internal/repository/trip"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/create"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/finish"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/get"
)

type Container struct {
	Config *config.Config
	Logger *slog.Logger
	Pool   *pgxpool.Pool
	Server *http.Server

	shutdownTelemetry func(context.Context) error
}

func New(ctx, baseCtx context.Context, cfg *config.Config) (*Container, error) {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		lvl = slog.LevelInfo
	}
	logger := telemetry.NewLogger(lvl)

	shutdownTelemetry, err := telemetry.Init(ctx, cfg.OTELServiceName, logger)
	if err != nil {
		return nil, fmt.Errorf("init telemetry: %w", err)
	}

	pool, err := postgres.NewPool(ctx, cfg)
	if err != nil {
		_ = shutdownTelemetry(ctx)
		return nil, fmt.Errorf("connection to db failed: %w", err)
	}

	txManager := transaction.NewManager(pool, cfg.DBQueryTimeout)

	tripRepo := trip.NewRepository(pool, cfg.DBQueryTimeout)

	metrics, err := telemetry.NewMetrics(tripRepo.CountActive)
	if err != nil {
		_ = shutdownTelemetry(ctx)
		pool.Close()
		return nil, fmt.Errorf("init metrics: %w", err)
	}

	createUC := create.NewUsecase(tripRepo, txManager, logger, metrics)
	getUC := get.NewUsecase(tripRepo)
	finishUC := finish.NewUsecase(tripRepo, txManager, logger, metrics)

	hCreate := httpCreate.NewHandler(createUC)
	hGet := httpGet.NewHandler(getUC)
	hFinish := httpFinish.NewHandler(finishUC)
	hService := httpService.NewHandler(pool, cfg.DBQueryTimeout)

	r := chi.NewRouter()
	r.Use(middleware.Recover(logger))
	r.Use(middleware.Tracing)
	r.Use(middleware.Logging(logger))
	r.Use(middleware.Metrics(otel.Meter("tripgo-http")))

	apiHandler := &api.ServerInterfaceWrapper{
		Handler: &apiAdapter{
			create:  hCreate,
			get:     hGet,
			finish:  hFinish,
			service: hService,
		},
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			domainerror.Write(w, r, &domain.ValidationError{
				Field:   "path",
				Message: "invalid parameter format",
			})
		},
	}

	r.Get("/health", apiHandler.Health)
	r.Get("/ready", apiHandler.Ready)

	r.Post("/api/v1/trips", apiHandler.CreateTrip)
	r.Get("/api/v1/trips/{tripId}", apiHandler.GetTrip)
	r.Post("/api/v1/trips/{tripId}/finish", apiHandler.FinishTrip)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           r,
		BaseContext:       func(_ net.Listener) context.Context { return baseCtx },
		ReadTimeout:       cfg.HTTPReadTimeout,
		ReadHeaderTimeout: cfg.HTTPReadHeaderTimeout,
		WriteTimeout:      cfg.HTTPWriteTimeout,
		IdleTimeout:       cfg.HTTPIdleTimeout,
	}

	return &Container{
		Config:            cfg,
		Logger:            logger,
		Pool:              pool,
		Server:            srv,
		shutdownTelemetry: shutdownTelemetry,
	}, nil
}

func (c *Container) Close(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	done := make(chan error, 1)
	go func() {
		err := c.shutdownTelemetry(ctx)
		c.Pool.Close()
		done <- err
	}()

	select {
	case err := <-done:
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			c.Logger.WarnContext(ctx, "telemetry shutdown failed", "error", err)
		}
		c.Logger.InfoContext(ctx, "service stopped")
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
