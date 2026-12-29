package secure

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIdentityReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "messages.key")
	first, err := LoadOrCreateIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	second, err := LoadOrCreateIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := first.Public().Fingerprint()
	b, _ := second.Public().Fingerprint()
	if a != b {
		t.Fatal("identity changed")
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreateIdentity(path); err == nil {
		t.Fatal("accepted public key file permissions")
	}
}
