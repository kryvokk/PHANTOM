package app

import (
	"context"
	"fmt"

	"github.com/kryvokk/PHANTOM/internal/config"
	"github.com/kryvokk/PHANTOM/internal/identity"
	"github.com/kryvokk/PHANTOM/internal/transport/i2p"
)

// RunNetworked starts the persistent I2P session and waits for shutdown.
func (a *App) RunNetworked(ctx context.Context, cfg config.I2PConfig, keyPath string) error {
	key, err := identity.LoadOrCreate(keyPath, func() (string, error) {
		return i2p.GenerateKey(ctx, cfg.SAMAddress, cfg.ConnectTimeout)
	})
	if err != nil {
		return fmt.Errorf("load identity: %w", err)
	}
	session, err := i2p.OpenWithKey(ctx, cfg.SAMAddress, cfg.ConnectTimeout, key)
	if err != nil {
		return fmt.Errorf("start I2P session (check router and SAM): %w", err)
	}
	defer session.Close()
	a.logger.Info("PHANTOM started", "version", Version, "destination", session.Destination())
	select {
	case <-ctx.Done():
		a.logger.Info("PHANTOM stopped", "reason", ctx.Err())
		return nil
	case <-session.Done():
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("I2P session disconnected")
	}
}
