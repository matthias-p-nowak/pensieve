// Package config loads the per-user Pensieve HTTP credential configuration.
package config

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
)

// Config contains the persistent HTTP server settings.
type Config struct {
	BearerToken   string `json:"bearer_token"`
	ListenAddress string `json:"listen_address,omitempty"`
}

// Load reads the global config and provisions a token on the first HTTP start.
func Load(serve bool) (Config, error) {
	var c Config
	path, err := FilePath()
	if err != nil {
		return c, err
	}
	b, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(b, &c); err != nil {
			return c, fmt.Errorf("read config: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return c, err
	}
	if c.BearerToken == "" && serve {
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return c, err
		}
		c.BearerToken = base64.RawURLEncoding.EncodeToString(raw)
		if c.ListenAddress == "" {
			c.ListenAddress = "127.0.0.1:8080"
		}
		if err := Save(c); err != nil {
			return c, err
		}
		fmt.Fprintf(os.Stderr, "Pensieve HTTP Bearer token (shown once): %s\n", c.BearerToken)
	}
	return c, nil
}

// FilePath returns the global per-user JSON configuration path.
func FilePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "pensieve", "config.json"), nil
}

// Save writes the global configuration with user-only access where supported.
func Save(c Config) error {
	path, err := FilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0600)
}

// ValidateListenAddress checks that address has a host and numeric TCP port.
func ValidateListenAddress(address string) error {
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("listen address must be host:port: %w", err)
	}
	if host == "" && address[0] != ':' {
		return fmt.Errorf("listen address host is missing")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("listen address port must be between 1 and 65535")
	}
	return nil
}
