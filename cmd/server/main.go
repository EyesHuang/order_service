package main

import (
	"log/slog"
	"net/http"
	"os"
	"syscall"

	"github.com/samber/do/v2"

	"orderservice/internal/app"
	"orderservice/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	}))

	i := do.New()
	do.ProvideValue(i, cfg)
	do.ProvideValue(i, logger)

	devMode := os.Getenv("DEV_MODE") == "true"
	app.RegisterProviders(i, devMode)

	closer, err := do.Invoke[*app.ServerCloser](i)
	if err != nil {
		logger.Error("failed to build app", "error", err)
		os.Exit(1)
	}

	go func() {
		logger.Info("server starting", "addr", closer.Addr())
		if err := closer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	i.ShutdownOnSignals(syscall.SIGTERM, os.Interrupt)
}
