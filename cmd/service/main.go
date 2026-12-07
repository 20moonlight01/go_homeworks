package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"

	"github.com/20moonlight01/go_homeworks/internal/config"
	"github.com/20moonlight01/go_homeworks/internal/container"
	"github.com/20moonlight01/go_homeworks/internal/infra/telemetry"
)

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		telemetry.NewLogger("", slog.LevelError).Error("config load failed", "error", err)
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var listenConfig net.ListenConfig
	grpcListener, err := listenConfig.Listen(ctx, "tcp", cfg.GRPCAddr)
	if err != nil {
		err = fmt.Errorf("listen grpc on %s: %w", cfg.GRPCAddr, err)
		telemetry.NewLogger(cfg.OTELServiceName, slog.LevelError).Error("grpc listener failed", "error", err)
		return err
	}
	defer func() { _ = grpcListener.Close() }()

	reqCtx, cancelRequests := context.WithCancel(context.Background())
	defer cancelRequests()

	c, err := container.New(ctx, reqCtx, cfg)
	if err != nil {
		telemetry.NewLogger(cfg.OTELServiceName, slog.LevelError).Error("container init failed", "error", err)
		return err
	}

	errCh := make(chan error, 2)
	go func() {
		c.Logger.Info("starting server", "addr", cfg.HTTPAddr)
		if err := c.Server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			c.Logger.Error("server error", "error", err)
			errCh <- err
		}
	}()
	go func() {
		c.Logger.Info("starting grpc server", "addr", cfg.GRPCAddr)
		if err := c.GRPCServer.Serve(grpcListener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			c.Logger.Error("grpc server error", "error", err)
			errCh <- err
		}
	}()

	var serverErr error
	select {
	case serverErr = <-errCh:
	case <-ctx.Done():
		c.Logger.Info("waiting for active requests on termination signal")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	shutdownErr := shutdownServers(shutdownCtx, c, cancelRequests)
	closeErr := c.Close(shutdownCtx)
	if err := shutdownCtx.Err(); err != nil {
		c.Logger.Warn("shutdown deadline exceeded, forcing exit", "error", err)
	}
	return errors.Join(serverErr, shutdownErr, closeErr)
}

func shutdownServers(ctx context.Context, c *container.Container, cancelRequests context.CancelFunc) error {
	grpcDone := make(chan struct{})
	go func() {
		defer close(grpcDone)
		c.GRPCServer.GracefulStop()
	}()

	httpErr := c.Server.Shutdown(ctx)
	if httpErr != nil {
		c.Logger.Error("http shutdown failed", "error", httpErr)
		cancelRequests()
		_ = c.Server.Close()
	}

	select {
	case <-grpcDone:
		return httpErr
	case <-ctx.Done():
		c.GRPCServer.Stop()
		return errors.Join(httpErr, ctx.Err())
	}
}
