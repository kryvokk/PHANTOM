package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"
)

const maxConfigSize = 1 << 20

type Config struct {
	Log LogConfig `yaml:"log"`
	I2P I2PConfig `yaml:"i2p"`
}

type LogConfig struct {
	Level string `yaml:"level"`
}

type I2PConfig struct {
	SAMAddress     string        `yaml:"sam_address"`
	ConnectTimeout time.Duration `yaml:"connect_timeout"`
}

func Defaults() Config {
	return Config{
		Log: LogConfig{Level: "info"},
		I2P: I2PConfig{
			SAMAddress:     "127.0.0.1:7656",
			ConnectTimeout: 10 * time.Second,
		},
	}
}

// Load reads a YAML file over the defaults. An empty path uses defaults only.
func Load(path string) (Config, error) {
	cfg := Defaults()
	if path == "" {
		return cfg, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open config: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxConfigSize+1))
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if len(data) > maxConfigSize {
		return Config{}, errors.New("config exceeds size limit")
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return Config{}, fmt.Errorf("decode config: %w", err)
		}
		return Config{}, errors.New("config must contain a single YAML document")
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("validate config: %w", err)
	}
	return cfg, nil
}

func (c Config) Validate() error {
	switch c.Log.Level {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("unsupported log level %q", c.Log.Level)
	}
	host, port, err := net.SplitHostPort(c.I2P.SAMAddress)
	if err != nil || host == "" {
		return fmt.Errorf("invalid SAM address %q: expected host:port", c.I2P.SAMAddress)
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("invalid SAM port %q", port)
	}
	if c.I2P.ConnectTimeout <= 0 {
		return errors.New("connect_timeout must be positive")
	}
	return nil
}
