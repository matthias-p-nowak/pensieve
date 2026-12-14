// Command pensieve runs the Pensieve MCP server over stdio or HTTP.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/matthias-p-nowak/pensieve/internal/config"
	"github.com/matthias-p-nowak/pensieve/internal/exchange"
	"github.com/matthias-p-nowak/pensieve/internal/markdown"
	"github.com/matthias-p-nowak/pensieve/internal/server"
	"github.com/matthias-p-nowak/pensieve/internal/store"
	"github.com/oklog/ulid/v2"
)

// main selects the stdio MCP transport or the explicit HTTP serve command.
func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(logger)
	args := os.Args[1:]
	mode, listen, filePath := "stdio", "", ""
	if len(args) > 0 {
		mode = args[0]
		if mode == "serve" {
			flags := flag.NewFlagSet("serve", flag.ExitOnError)
			flags.StringVar(&listen, "listen", "", "HTTP listen address (overrides global config)")
			if err := flags.Parse(args[1:]); err != nil {
				logger.Error("parse serve arguments", "error", err)
				os.Exit(2)
			}
			if flags.NArg() != 0 {
				logger.Error("invalid serve arguments", "usage", "pensieve serve [--listen address]")
				os.Exit(2)
			}
			flags.Visit(func(f *flag.Flag) {
				if f.Name == "listen" {
					listen = f.Value.String()
				}
			})
		} else if mode == "import" || mode == "export" {
			if len(args) != 2 {
				logger.Error("file path required", "usage", "pensieve import <file> | pensieve export <file.json.zst>")
				os.Exit(2)
			}
			filePath = args[1]
		} else if mode == "config" {
			if err := runConfig(args[1:], os.Stdout); err != nil {
				logger.Error("configuration command failed", "error", err)
				os.Exit(1)
			}
			return
		} else {
			logger.Error("invalid command", "usage", "pensieve [serve [--listen address] | import <file> | export <file.json.zst> | config [show|set listen-address <host:port>]]")
			os.Exit(2)
		}
	}
	cfg := config.Config{}
	var err error
	if mode == "serve" {
		cfg, err = config.Load(true)
		if err != nil {
			logger.Error("load configuration", "error", err)
			os.Exit(1)
		}
		listen = resolveListenAddress(listen, cfg.ListenAddress)
	}
	db, err := store.Open()
	if err != nil {
		logger.Error("open database", "error", err)
		os.Exit(1)
	}
	defer db.Close()
	s := server.New(db)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if mode == "stdio" {
		err = s.Run(ctx)
	} else if mode == "serve" {
		err = s.Serve(ctx, listen, cfg.BearerToken)
	} else if mode == "import" {
		err = importFile(ctx, db, filePath)
	} else if mode == "export" {
		err = exportFile(ctx, db, filePath)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		logger.Error("server stopped with error", "error", err)
		os.Exit(1)
	}
}

// runConfig displays global settings or updates the persistent listen address.
func runConfig(args []string, output io.Writer) error {
	if len(args) == 0 || (len(args) == 1 && args[0] == "show") {
		cfg, err := config.Load(false)
		if err != nil {
			return err
		}
		path, err := config.FilePath()
		if err != nil {
			return err
		}
		address := resolveListenAddress("", cfg.ListenAddress)
		tokenStatus := "not generated"
		if cfg.BearerToken != "" {
			tokenStatus = "configured (redacted)"
		}
		_, err = fmt.Fprintf(output, "Config file: %s\nListen address: %s\nBearer token: %s\n", path, address, tokenStatus)
		return err
	}
	if len(args) == 3 && args[0] == "set" && args[1] == "listen-address" {
		if err := config.ValidateListenAddress(args[2]); err != nil {
			return err
		}
		cfg, err := config.Load(false)
		if err != nil {
			return err
		}
		cfg.ListenAddress = args[2]
		if err := config.Save(cfg); err != nil {
			return err
		}
		_, err = fmt.Fprintf(output, "Saved listen_address: %s\n", cfg.ListenAddress)
		return err
	}
	return fmt.Errorf("usage: pensieve config [show | set listen-address <host:port>]")
}

// resolveListenAddress applies CLI override, config value, and the default in order.
func resolveListenAddress(override, configured string) string {
	if override != "" {
		return override
	}
	if configured != "" {
		return configured
	}
	return "127.0.0.1:8080"
}

// importFile imports a Markdown document or a versioned Pensieve snapshot.
func importFile(ctx context.Context, db *store.DB, path string) error {
	extension := strings.ToLower(path)
	if strings.HasSuffix(extension, ".json.zst") {
		snapshot, err := exchange.ReadSnapshot(path)
		if err != nil {
			return err
		}
		if err := db.ImportSnapshot(ctx, snapshot); err != nil {
			return err
		}
		slog.Info("snapshot imported", "path", path, "documents", len(snapshot.Documents))
		return nil
	}
	if !strings.EqualFold(filepath.Ext(path), ".md") {
		return fmt.Errorf("unsupported import type %q: expected .md or .json.zst", filepath.Ext(path))
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	blocks := markdown.Split(string(content))
	if len(blocks) == 0 {
		return fmt.Errorf("Markdown file is empty")
	}
	provenance, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	doc := store.Document{ID: ulid.Make().String(), Title: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), Provenance: provenance, CreatedAt: store.Now(), UpdatedAt: store.Now(), Tags: []string{}, Sections: make([]store.Section, 0, len(blocks))}
	ids := make([]string, len(blocks))
	for i := range ids {
		ids[i] = ulid.Make().String()
	}
	for i, b := range blocks {
		parent := ""
		if b.Parent >= 0 && b.Parent < i {
			parent = ids[b.Parent]
		}
		doc.Sections = append(doc.Sections, store.Section{ID: ids[i], Ordinal: i, Heading: b.Heading, HeadingLevel: b.Level, ParentSectionID: parent, Body: b.Body, SourceStart: &b.Start, SourceEnd: &b.End, SourcePositionUnit: "line"})
	}
	if err := db.InsertDocument(ctx, doc); err != nil {
		return err
	}
	slog.Info("Markdown imported", "path", path, "document_id", doc.ID, "sections", len(doc.Sections))
	return nil
}

// exportFile writes a complete compressed snapshot to the requested path.
func exportFile(ctx context.Context, db *store.DB, path string) error {
	if !strings.HasSuffix(strings.ToLower(path), ".json.zst") {
		return fmt.Errorf("export path must end in .json.zst")
	}
	snapshot, err := db.ExportSnapshot(ctx)
	if err != nil {
		return err
	}
	if err := exchange.WriteSnapshot(path, snapshot); err != nil {
		return err
	}
	slog.Info("snapshot exported", "path", path, "documents", len(snapshot.Documents))
	return nil
}
