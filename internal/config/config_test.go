package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{"defaults", "", ""},
		{"partial", "log:\n  level: debug\ni2p:\n  connect_timeout: 3s\n", ""},
		{"unknown field", "log:\n  typo: info\n", "field typo"},
		{"bad level", "log:\n  level: noisy\n", "log level"},
		{"bad address", "i2p:\n  sam_address: localhost\n", "SAM address"},
		{"bad port", "i2p:\n  sam_address: localhost:70000\n", "SAM port"},
		{"bad timeout", "i2p:\n  connect_timeout: 0s\n", "positive"},
		{"bad duration", "i2p:\n  connect_timeout: soon\n", "decode config"},
		{"multiple documents", "{}\n---\n{}\n", "single YAML"},
		{"oversized", strings.Repeat("x", maxConfigSize+1), "size limit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(path)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("got %v, want error containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tt.name == "partial" && (cfg.Log.Level != "debug" || cfg.I2P.ConnectTimeout != 3*time.Second || cfg.I2P.SAMAddress != Defaults().I2P.SAMAddress) {
				t.Fatalf("unexpected config: %+v", cfg)
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Fatal("expected error")
	}
}

func TestLoadDefault(t *testing.T) {
	cfg, err := Load("")
	if err != nil || cfg != Defaults() {
		t.Fatalf("got %+v, %v", cfg, err)
	}
}
