package identity

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func testKey() string {
	return base64.StdEncoding.EncodeToString(make([]byte, 663))
}

func TestLoadOrCreate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "identity.key")
	key, err := LoadOrCreate(path, func() (string, error) { return testKey(), nil })
	if err != nil || key != testKey() {
		t.Fatalf("create failed: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatalf("identity permissions: %v", err)
	}
	key, err = LoadOrCreate(path, func() (string, error) {
		t.Fatal("unexpected regeneration")
		return "", nil
	})
	if err != nil || key != testKey() {
		t.Fatalf("reload failed: %v", err)
	}
}

func TestRejectUnsafeIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "identity.key")
	if _, err := LoadOrCreate(path, func() (string, error) { return testKey(), nil }); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreate(path, func() (string, error) {
		return "", errors.New("must not regenerate")
	}); err == nil {
		t.Fatal("expected permission error")
	}
}

func TestConcurrentCreation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "identity.key")
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if key, err := LoadOrCreate(path, func() (string, error) { return testKey(), nil }); err != nil || key != testKey() {
				t.Errorf("concurrent creation failed: %v", err)
			}
		}()
	}
	wg.Wait()
}
