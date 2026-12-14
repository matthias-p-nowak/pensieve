// Package store implements the local SQLite memory database.
package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	_ "modernc.org/sqlite"
)

// DB wraps the SQLite connection pool.
type DB struct{ SQL *sql.DB }

// Close releases the database connection pool.
func (db *DB) Close() error { return db.SQL.Close() }

// Open opens the per-user database, enables WAL, and creates the initial schema.
func Open() (*DB, error) {
	var dir string
	var err error
	if runtime.GOOS == "windows" {
		dir = os.Getenv("LOCALAPPDATA")
		if dir == "" {
			return nil, fmt.Errorf("LOCALAPPDATA is not set")
		}
	} else if os.Getenv("XDG_DATA_HOME") != "" {
		dir = os.Getenv("XDG_DATA_HOME")
	} else {
		dir, err = os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(dir, ".local", "share")
	}
	dir = filepath.Join(dir, "pensieve")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return OpenAt(filepath.Join(dir, "pensieve.db"))
}

// OpenAt opens a database at path and initializes its schema for local and test use.
func OpenAt(path string) (*DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for _, q := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA foreign_keys=ON",
		"PRAGMA busy_timeout=5000",
		`CREATE TABLE IF NOT EXISTS documents (id TEXT PRIMARY KEY, title TEXT, category TEXT, provenance TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS sections (id TEXT PRIMARY KEY, document_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE, ordinal INTEGER NOT NULL, heading TEXT, heading_level INTEGER, parent_section_id TEXT REFERENCES sections(id) ON DELETE CASCADE, body TEXT NOT NULL, source_start INTEGER, source_end INTEGER, source_position_unit TEXT, UNIQUE(document_id, ordinal))`,
		`CREATE TABLE IF NOT EXISTS document_tags (document_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE, tag TEXT NOT NULL, PRIMARY KEY(document_id, tag))`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS sections_fts USING fts5(heading, body, content='sections', content_rowid='rowid')`,
		`CREATE TRIGGER IF NOT EXISTS sections_ai AFTER INSERT ON sections BEGIN INSERT INTO sections_fts(rowid,heading,body) VALUES(new.rowid,new.heading,new.body); END`,
		`CREATE TRIGGER IF NOT EXISTS sections_ad AFTER DELETE ON sections BEGIN INSERT INTO sections_fts(sections_fts,rowid,heading,body) VALUES('delete',old.rowid,old.heading,old.body); END`,
		`CREATE TRIGGER IF NOT EXISTS sections_au AFTER UPDATE ON sections BEGIN INSERT INTO sections_fts(sections_fts,rowid,heading,body) VALUES('delete',old.rowid,old.heading,old.body); INSERT INTO sections_fts(rowid,heading,body) VALUES(new.rowid,new.heading,new.body); END`,
	} {
		if _, err := db.Exec(q); err != nil {
			db.Close()
			return nil, fmt.Errorf("initialize database: %w", err)
		}
	}
	return &DB{SQL: db}, nil
}

// Now returns a UTC timestamp in the database's sortable RFC3339 format.
func Now() string { return time.Now().UTC().Format(time.RFC3339Nano) }
