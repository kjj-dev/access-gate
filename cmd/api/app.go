package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"accessgate/internal/config"
	"accessgate/internal/httpserver"
	"accessgate/internal/infrastructure/logging"
)

type App struct {
	logger          *slog.Logger
	server          *http.Server
	shutdownTimeout time.Duration
}

func newApp(cfg config.Config) (*App, error) {
	rootLogger := logging.New(
		os.Stdout,
		cfg.Log.Level,
	).With("service", "accessgate")

	appLogger := rootLogger.With("component", "app")
	routerLogger := rootLogger.With("component", "router")
	serverLogger := rootLogger.With("component", "httpserver")

	server := httpserver.New(
		cfg,
		newRouter(routerLogger),
		serverLogger,
	)

	return &App{
		logger:          appLogger,
		server:          server,
		shutdownTimeout: cfg.Server.ShutdownTimeout,
	}, nil
}

func (a *App) Run(ctx context.Context) error {
	serverErr := make(chan error, 1)

	go func() {
		a.logger.Info(
			"starting HTTP server",
			"addr", a.server.Addr,
		)

		err := a.server.ListenAndServe()

		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}

		serverErr <- err
	}()

	select {
	case err := <-serverErr:
		if err != nil {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil

	case <-ctx.Done():
		a.logger.Info("shutting down HTTP server")
	}

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		a.shutdownTimeout,
	)
	defer cancel()

	if err := a.server.Shutdown(shutdownCtx); err != nil {
		closeErr := a.server.Close()
		serveErr := <-serverErr

		return errors.Join(
			fmt.Errorf("shutdown HTTP server: %w", err),
			closeErr,
			serveErr,
		)
	}

	if err := <-serverErr; err != nil {
		return fmt.Errorf("serve HTTP: %w", err)
	}

	a.logger.Info("HTTP server stopped")

	return nil
}
