package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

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
		telemetry.NewLogger(slog.LevelError).Error("config load failed", "error", err)
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	reqCtx, cancelRequests := context.WithCancel(context.Background())
	defer cancelRequests()

	c, err := container.New(ctx, reqCtx, cfg)
	if err != nil {
		telemetry.NewLogger(slog.LevelError).Error("container init failed", "error", err)
		return err
	}

	errCh := make(chan error, 1)
	go func() {
		c.Logger.Info("starting server", "addr", cfg.HTTPAddr)
		if err := c.Server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			c.Logger.Error("server error", "error", err)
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

	var httpShutdownErr error
	if serverErr == nil {
		httpShutdownErr = c.Server.Shutdown(shutdownCtx)
		if httpShutdownErr != nil {
			c.Logger.Error("shutdown error", "error", httpShutdownErr)
			cancelRequests()
			_ = c.Server.Close()
		}
	} else {
		cancelRequests()
		_ = c.Server.Close()
	}

	closeErr := c.Close(shutdownCtx)
	if closeErr != nil {
		c.Logger.Warn("shutdown deadline exceeded, forcing exit", "error", closeErr)
	}
	return errors.Join(serverErr, httpShutdownErr, closeErr)
}
