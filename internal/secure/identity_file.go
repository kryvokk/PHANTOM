package secure

import (
	"crypto/ecdh"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// LoadOrCreateIdentity stores a 64-byte secret in a private local file.
func LoadOrCreateIdentity(path string) (*Identity, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("key directory must be private")
	}
	load := func() (*Identity, error) {
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return nil, errors.New("key file must be private")
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		opened, err := f.Stat()
		if err != nil || !os.SameFile(info, opened) {
			return nil, errors.New("key file changed")
		}
		data, err := io.ReadAll(io.LimitReader(f, 65))
		if err != nil || len(data) != 64 {
			return nil, errors.New("invalid key file")
		}
		defer clear(data)
		enc, err := ecdh.X25519().NewPrivateKey(data[32:])
		if err != nil {
			return nil, err
		}
		return &Identity{sign: ed25519.NewKeyFromSeed(data[:32]), encrypt: enc}, nil
	}
	id, err := load()
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return id, err
	}
	id, err = Generate()
	if err != nil {
		return nil, err
	}
	data := append(id.sign.Seed(), id.encrypt.Bytes()...)
	defer clear(data)
	f, err := os.CreateTemp(dir, ".keys-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if err := os.Link(f.Name(), path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return load()
		}
		return nil, fmt.Errorf("publish message keys: %w", err)
	}
	return id, nil
}
