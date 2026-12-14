package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestLoadCreatesAndReusesBearerToken checks first-run token persistence.
func TestLoadCreatesAndReusesBearerToken(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	if runtime.GOOS == "windows" {
		t.Setenv("APPDATA", root)
	}
	first, err := Load(true)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.BearerToken) < 40 {
		t.Fatalf("generated token is unexpectedly short: %d", len(first.BearerToken))
	}
	data, err := os.ReadFile(filepath.Join(root, "pensieve", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved Config
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved != first {
		t.Fatalf("saved config %#v differs from loaded config %#v", saved, first)
	}
	if first.ListenAddress != "127.0.0.1:8080" {
		t.Fatalf("default listen address = %q", first.ListenAddress)
	}
	saved.ListenAddress = "192.168.1.5:9000"
	data, err = json.MarshalIndent(saved, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pensieve", "config.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	second, err := Load(true)
	if err != nil {
		t.Fatal(err)
	}
	if second != saved {
		t.Fatalf("subsequent config = %#v, want %#v", second, saved)
	}
}
