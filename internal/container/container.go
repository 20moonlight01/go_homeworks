package container

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"google.golang.org/grpc"

	"github.com/20moonlight01/go_homeworks/internal/config"
	"github.com/20moonlight01/go_homeworks/internal/consumer/tripcommands"
	domain "github.com/20moonlight01/go_homeworks/internal/domain/trip"
	"github.com/20moonlight01/go_homeworks/internal/gateway/push"
	api "github.com/20moonlight01/go_homeworks/internal/generated"
	grpctransport "github.com/20moonlight01/go_homeworks/internal/grpc"
	grpcAdd "github.com/20moonlight01/go_homeworks/internal/grpc/trip/addposition"
	grpcCreate "github.com/20moonlight01/go_homeworks/internal/grpc/trip/create"
	grpcFinish "github.com/20moonlight01/go_homeworks/internal/grpc/trip/finish"
	grpcGet "github.com/20moonlight01/go_homeworks/internal/grpc/trip/get"
	grpcList "github.com/20moonlight01/go_homeworks/internal/grpc/trip/listpositions"
	"github.com/20moonlight01/go_homeworks/internal/http/domainerror"
	"github.com/20moonlight01/go_homeworks/internal/http/middleware"
	httpService "github.com/20moonlight01/go_homeworks/internal/http/service"
	httpCreate "github.com/20moonlight01/go_homeworks/internal/http/trip/create"
	httpFinish "github.com/20moonlight01/go_homeworks/internal/http/trip/finish"
	httpGet "github.com/20moonlight01/go_homeworks/internal/http/trip/get"
	httpCreatePosition "github.com/20moonlight01/go_homeworks/internal/http/trip/position/create"
	httpListPosition "github.com/20moonlight01/go_homeworks/internal/http/trip/position/list"
	"github.com/20moonlight01/go_homeworks/internal/infra/cache"
	"github.com/20moonlight01/go_homeworks/internal/infra/kafka"
	"github.com/20moonlight01/go_homeworks/internal/infra/postgres"
	"github.com/20moonlight01/go_homeworks/internal/infra/postgres/transaction"
	"github.com/20moonlight01/go_homeworks/internal/infra/ratelimit"
	"github.com/20moonlight01/go_homeworks/internal/infra/retry"
	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
	"github.com/20moonlight01/go_homeworks/internal/model"
	"github.com/20moonlight01/go_homeworks/internal/repository/trip"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/create"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/finish"
	"github.com/20moonlight01/go_homeworks/internal/usecase/trip/get"
	listPosition "github.com/20moonlight01/go_homeworks/internal/usecase/trip/position/list"
	savePosition "github.com/20moonlight01/go_homeworks/internal/usecase/trip/position/save"
	"github.com/20moonlight01/go_homeworks/internal/worker/positions"
)

type Container struct {
	Config     *config.Config
	Logger     *slog.Logger
	Pool       *pgxpool.Pool
	Server     *http.Server
	GRPCServer *grpc.Server

	shutdownTelemetry func(context.Context) error

	cacheCancel   context.CancelFunc
	scannerCancel context.CancelFunc
	workerCancel  context.CancelFunc
	workerWG      sync.WaitGroup

	consumerCancel      context.CancelFunc
	consumerDrainCancel context.CancelFunc
	consumerDone        chan struct{}

	pushGateway   *push.Gateway
	eventProducer *kafka.Producer
}

func New(ctx, baseCtx context.Context, cfg *config.Config) (*Container, error) {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		lvl = slog.LevelInfo
	}
	logger := telemetry.NewLogger(cfg.OTELServiceName, lvl)

	shutdownTelemetry, err := telemetry.InitOTLP(ctx, cfg.OTELServiceName, logger)
	if err != nil {
		return nil, fmt.Errorf("init telemetry: %w", err)
	}

	retryMetrics, err := telemetry.NewRetryMetrics(otel.Meter("tripgo-retry"))
	if err != nil {
		_ = shutdownTelemetry(ctx)
		return nil, fmt.Errorf("init retry metrics: %w", err)
	}
	outgoingRetry := retry.New(retry.Policy{
		MaxAttempts: int(cfg.Retry.MaxAttempts),
		Initial:     cfg.Retry.Initial,
		Max:         cfg.Retry.Max,
		Multiplier:  cfg.Retry.Multiplier,
		Jitter:      cfg.Retry.Jitter,
	}, logger, retryMetrics)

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

	tripCache, err := cache.New(tripRepo, cfg.CacheTTL, cfg.DBQueryTimeout, int(cfg.CacheMaxEntries), int(cfg.CacheShards), otel.Meter("tripgo-cache"))
	if err != nil {
		_ = shutdownTelemetry(ctx)
		pool.Close()
		return nil, fmt.Errorf("init trip cache: %w", err)
	}

	eventProducer, err := kafka.NewProducer(cfg.BrokerBrokers, cfg.TripEventsTopic, cfg.BrokerRequestTimeout, outgoingRetry)
	if err != nil {
		_ = shutdownTelemetry(ctx)
		pool.Close()
		return nil, fmt.Errorf("init event producer: %w", err)
	}

	pending := positions.NewPendingSet()

	createUC := create.NewUsecase(tripRepo, txManager, logger, metrics, tripCache)
	getUC := get.NewUsecase(tripCache)
	finishUC := finish.NewUsecase(tripRepo, txManager, eventProducer, logger, metrics, tripCache)
	savePositionUC := savePosition.NewUsecase(tripRepo, txManager, logger, metrics, pending, tripCache)
	listPositionsUC := listPosition.NewUsecase(tripRepo, tripRepo)

	grpcServer, err := grpctransport.NewServer(logger, &grpcAdapter{
		create:        grpcCreate.NewHandler(createUC),
		get:           grpcGet.NewHandler(getUC),
		finish:        grpcFinish.NewHandler(finishUC),
		addPosition:   grpcAdd.NewHandler(savePositionUC),
		listPositions: grpcList.NewHandler(listPositionsUC),
	})
	if err != nil {
		_ = eventProducer.Close()
		_ = shutdownTelemetry(ctx)
		pool.Close()
		return nil, fmt.Errorf("init grpc server: %w", err)
	}

	hCreate := httpCreate.NewHandler(createUC)
	hGet := httpGet.NewHandler(getUC)
	hFinish := httpFinish.NewHandler(finishUC)
	hSavePosition := httpCreatePosition.NewHandler(savePositionUC)
	hListPositions := httpListPosition.NewHandler(listPositionsUC)
	hService := httpService.NewHandler(pool, cfg.DBQueryTimeout)

	r := chi.NewRouter()
	r.Use(middleware.Recover(logger))
	r.Use(middleware.Tracing)
	r.Use(middleware.Logging(logger))
	r.Use(middleware.Metrics(otel.Meter("tripgo-http")))

	apiHandler := &api.ServerInterfaceWrapper{
		Handler: &apiAdapter{
			create:        hCreate,
			get:           hGet,
			finish:        hFinish,
			savePosition:  hSavePosition,
			listPositions: hListPositions,
			service:       hService,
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

	r.Post("/api/v1/trips/{tripId}/positions", apiHandler.CreateTripPosition)
	r.Get("/api/v1/trips/{tripId}/positions", apiHandler.ListTripPositions)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           r,
		BaseContext:       func(_ net.Listener) context.Context { return baseCtx },
		ReadTimeout:       cfg.HTTPReadTimeout,
		ReadHeaderTimeout: cfg.HTTPReadHeaderTimeout,
		WriteTimeout:      cfg.HTTPWriteTimeout,
		IdleTimeout:       cfg.HTTPIdleTimeout,
	}

	queue := make(chan model.StaleTrip, cfg.PositionQueueSize)
	pushLimiter := ratelimit.New(cfg.PushRateLimitRPS, cfg.PushRateLimitBurst)
	pushGateway, err := push.NewGateway(cfg.PushGRPCAddr, cfg.PushRequestTimeout, outgoingRetry, pushLimiter, logger)
	if err != nil {
		grpcServer.Stop()
		_ = eventProducer.Close()
		_ = shutdownTelemetry(ctx)
		pool.Close()
		return nil, fmt.Errorf("init push gateway: %w", err)
	}

	scanner := positions.NewScanner(
		tripRepo,
		pending,
		queue,
		cfg.PositionCheckInterval,
		cfg.PositionStaleAfter,
		logger,
		nil,
		positions.RealTickerFactory,
	)

	c := &Container{
		Config:            cfg,
		Logger:            logger,
		Pool:              pool,
		Server:            srv,
		GRPCServer:        grpcServer,
		shutdownTelemetry: shutdownTelemetry,
		pushGateway:       pushGateway,
		eventProducer:     eventProducer,
	}

	workerPool := positions.NewWorkerPool(
		queue,
		pending,
		pushGateway,
		int(cfg.PositionWorkers),
		cfg.PushRequestTimeout,
		logger, nil,
		&c.workerWG,
	)

	workerMetrics, err := telemetry.NewWorkerMetrics(
		func() int64 { return int64(len(queue)) },
		workerPool.ActiveWorkers,
	)
	if err != nil {
		_ = pushGateway.Close()
		grpcServer.Stop()
		_ = eventProducer.Close()
		_ = shutdownTelemetry(ctx)
		pool.Close()
		return nil, fmt.Errorf("init worker metrics: %w", err)
	}

	scanner.SetMetrics(workerMetrics)
	workerPool.SetMetrics(workerMetrics)

	appCtx := context.WithoutCancel(baseCtx)
	cacheCtx, cacheCancel := context.WithCancel(appCtx)
	c.cacheCancel = cacheCancel
	c.workerWG.Go(func() {
		logger.InfoContext(cacheCtx, "trip cache cleanup started")
		tripCache.Run(cacheCtx)
		logger.InfoContext(cacheCtx, "trip cache cleanup stopped")
	})

	scannerCtx, scannerCancel := context.WithCancel(appCtx)
	workerCtx, workerCancel := context.WithCancel(appCtx)
	c.scannerCancel = scannerCancel
	c.workerCancel = workerCancel

	c.workerWG.Add(1)
	go func() {
		defer c.workerWG.Done()
		defer close(queue)
		scanner.Run(scannerCtx)
	}()
	workerPool.Run(workerCtx)

	consumer := kafka.NewConsumer(
		cfg.BrokerBrokers,
		cfg.ConsumerGroup,
		cfg.TripCommandsTopic,
		cfg.TripCommandsDLQTopic,
		cfg.BrokerRequestTimeout,
		tripcommands.NewHandler(createUC),
		logger,
	)
	consumerCtx, consumerCancel := context.WithCancel(appCtx)
	drainCtx, consumerDrainCancel := context.WithCancel(appCtx)
	c.consumerCancel = consumerCancel
	c.consumerDrainCancel = consumerDrainCancel
	c.consumerDone = make(chan struct{})
	go func() {
		defer close(c.consumerDone)
		if err := consumer.Run(consumerCtx, drainCtx); err != nil {
			logger.ErrorContext(drainCtx, "trip commands consumer failed", "error", err)
		}
	}()

	return c, nil
}

func (c *Container) Close(ctx context.Context) error {
	c.cacheCancel()
	c.scannerCancel()
	c.consumerCancel()
	defer c.workerCancel()
	defer c.consumerDrainCancel()

	done := make(chan error, 1)
	go func() {
		c.workerWG.Wait()
		<-c.consumerDone
		if err := c.pushGateway.Close(); err != nil {
			c.Logger.WarnContext(ctx, "close push client failed", "error", err)
		}
		if err := c.eventProducer.Close(); err != nil {
			c.Logger.WarnContext(ctx, "close event producer failed", "error", err)
		}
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
		c.Logger.InfoContext(ctx, "workers stopped gracefully")
		c.Logger.InfoContext(ctx, "service stopped")
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
