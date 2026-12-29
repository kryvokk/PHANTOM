package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/kryvokk/PHANTOM/internal/app"
	"github.com/kryvokk/PHANTOM/internal/config"
)

func main() {
	os.Exit(run())
}

func run() int {
	path := flag.String("config", "", "path to YAML configuration")
	identityPath := flag.String("identity", "", "private identity file (default: user config directory)")
	flag.Parse()

	cfg, err := config.Load(*path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.Log.Level)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *identityPath == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		*identityPath = filepath.Join(dir, "phantom", "identity.key")
	}
	application := app.New(logger)
	if err := application.RunNetworked(ctx, cfg.I2P, *identityPath); err != nil {
		logger.Error("PHANTOM failed", "error", err)
		return 1
	}
	return 0
}
