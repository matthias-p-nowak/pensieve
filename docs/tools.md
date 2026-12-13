# Development tools

## Go + SQLite FTS5 spike

For the temporary Go spike, installed Fedora packages with `sudo dnf install -y golang gcc sqlite-devel`. The spike used `github.com/mattn/go-sqlite3` with the `sqlite_fts5` build tag; `go run -tags sqlite_fts5 .` successfully created an FTS5 table and searched it. The temporary source and module files were kept under `tmp/` and removed after the check.
