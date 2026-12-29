package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/kryvokk/PHANTOM/internal/cli"
	"github.com/kryvokk/PHANTOM/internal/config"
	"github.com/kryvokk/PHANTOM/internal/identity"
	"github.com/kryvokk/PHANTOM/internal/secure"
	"github.com/kryvokk/PHANTOM/internal/storage"
	"github.com/kryvokk/PHANTOM/internal/transport/i2p"
)

// RunNetworked starts the persistent I2P session and interactive messenger.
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
	dir := filepath.Dir(keyPath)
	messageID, err := secure.LoadOrCreateIdentity(filepath.Join(dir, "messages.key"))
	if err != nil {
		return fmt.Errorf("load messaging keys: %w", err)
	}
	store, err := storage.Open(ctx, filepath.Join(dir, "phantom.db"))
	if err != nil {
		return fmt.Errorf("open storage: %w", err)
	}
	defer store.Close()

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-session.Done():
			cancel()
		case <-runCtx.Done():
		}
	}()
	a.logger.Info("PHANTOM started", "version", Version)
	chat := cli.New(session, messageID, store, os.Stdout)
	err = chat.Run(runCtx, os.Stdin)
	if ctx.Err() == nil && runCtx.Err() != nil {
		return fmt.Errorf("I2P session disconnected")
	}
	return err
}
