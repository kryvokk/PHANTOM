package app

import (
	"context"
	"log/slog"
)

const Version = "0.1.0"

type App struct {
	logger *slog.Logger
}

func New(logger *slog.Logger) *App {
	return &App{
		logger: logger,
	}
}

func (a *App) Run(ctx context.Context) {
	a.logger.Info("PHANTOM started",
		"version", Version,
	)

	<-ctx.Done()

	a.logger.Info("PHANTOM stopped",
		"reason", ctx.Err(),
	)
}
