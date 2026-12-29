// Package identity stores the private I2P destination used by PHANTOM.
package identity

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/kryvokk/PHANTOM/internal/transport/i2p"
)

const maxKeySize = 32768

// LoadOrCreate loads a private key or generates one without overwriting an
// existing identity. The containing directory must be private.
func LoadOrCreate(path string, generate func() (string, error)) (string, error) {
	if path == "" {
		return "", errors.New("identity path is empty")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("create identity directory: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return "", errors.New("identity directory must be private (mode 0700)")
	}
	key, err := load(path)
	if err == nil {
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	key, err = generate()
	if err != nil {
		return "", fmt.Errorf("generate identity: %w", err)
	}
	if !i2p.ValidPrivateKey(key) {
		return "", errors.New("invalid generated identity")
	}
	f, err := os.CreateTemp(dir, ".identity-*")
	if err != nil {
		return "", fmt.Errorf("create temporary identity: %w", err)
	}
	defer os.Remove(f.Name())
	if _, err = io.WriteString(f, key); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return "", fmt.Errorf("write identity: %w", err)
	}
	if closeErr != nil {
		return "", fmt.Errorf("close identity: %w", closeErr)
	}
	// Link publishes the completed file without replacing a concurrent writer.
	if err := os.Link(f.Name(), path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return load(path)
		}
		return "", fmt.Errorf("publish identity: %w", err)
	}
	return key, nil
}

func load(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return "", errors.New("identity must be a regular private file (mode 0600)")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open identity: %w", err)
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return "", errors.New("identity file changed while opening")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxKeySize+1))
	if err != nil {
		return "", fmt.Errorf("read identity: %w", err)
	}
	key := strings.TrimSpace(string(data))
	if len(data) > maxKeySize || !i2p.ValidPrivateKey(key) {
		return "", errors.New("invalid stored identity")
	}
	return key, nil
}
