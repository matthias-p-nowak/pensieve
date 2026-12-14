package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/matthias-p-nowak/pensieve/internal/config"
	"github.com/matthias-p-nowak/pensieve/internal/store"
)

// TestResolveListenAddressChecksPrecedence covers CLI, config, and default values.
func TestResolveListenAddressChecksPrecedence(t *testing.T) {
	for _, test := range []struct{ name, override, configured, want string }{
		{name: "CLI override", override: "0.0.0.0:9000", configured: "192.168.1.2:8080", want: "0.0.0.0:9000"},
		{name: "config value", configured: "192.168.1.2:8080", want: "192.168.1.2:8080"},
		{name: "default", want: "127.0.0.1:8080"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := resolveListenAddress(test.override, test.configured); got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}

// TestMarkdownImportAndSnapshotExport checks the command handlers as one workflow.
func TestMarkdownImportAndSnapshotExport(t *testing.T) {
	ctx := context.Background()
	db, err := store.OpenAt(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	markdownPath := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(markdownPath, []byte("# Heading\nfirst section\n## Child\nsecond section"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := importFile(ctx, db, markdownPath); err != nil {
		t.Fatal(err)
	}
	snapshot, err := db.ExportSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Documents) != 1 || len(snapshot.Documents[0].Sections) != 2 {
		t.Fatalf("unexpected imported Markdown: %#v", snapshot.Documents)
	}
	archivePath := filepath.Join(t.TempDir(), "all.json.zst")
	if err := exportFile(ctx, db, archivePath); err != nil {
		t.Fatal(err)
	}
	clone, err := store.OpenAt(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer clone.Close()
	if err := importFile(ctx, clone, archivePath); err != nil {
		t.Fatal(err)
	}
	cloned, err := clone.ExportSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cloned.Documents) != 1 || len(cloned.Documents[0].Sections) != 2 {
		t.Fatalf("unexpected snapshot import: %#v", cloned.Documents)
	}
}

// TestRunConfigShowsAndUpdatesSettings checks safe display and persistent edits.
func TestRunConfigShowsAndUpdatesSettings(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	if runtime.GOOS == "windows" {
		t.Setenv("APPDATA", root)
	}
	path, err := config.FilePath()
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := runConfig([]string{"show"}, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Listen address: 127.0.0.1:8080") || !strings.Contains(output.String(), "Bearer token: not generated") {
		t.Fatalf("unexpected initial config display: %s", output.String())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("show should not create config file; stat error=%v", err)
	}
	output.Reset()
	if err := runConfig([]string{"set", "listen-address", ":8082"}, &output); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddress != ":8082" {
		t.Fatalf("saved address = %q", cfg.ListenAddress)
	}
	cfg.BearerToken = "sensitive-token-value"
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	output.Reset()
	if err := runConfig(nil, &output); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), cfg.BearerToken) || !strings.Contains(output.String(), "configured (redacted)") {
		t.Fatalf("config display did not redact token: %s", output.String())
	}
	if err := runConfig([]string{"set", "listen-address", "not-an-address"}, &output); err == nil {
		t.Fatal("invalid listen address was accepted")
	}
}
