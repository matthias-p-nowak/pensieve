# Design

## Server and transports

Pensieve is implemented in Go and targets Windows and Linux. Running `pensieve` with no subcommand starts the MCP server over stdin/stdout. Running `pensieve serve` starts its HTTP server. The same MCP capabilities are available through both modes:

- stdin/stdout for MCP clients that launch the process directly.
- HTTP, started explicitly with `pensieve serve`. Support both Streamable HTTP and legacy HTTP+SSE so newer and older clients can connect. Streamable HTTP is the current standard; HTTP+SSE is retained for backwards compatibility.

All transports provide the same Pensieve MCP capabilities. Keep transport selection at the process boundary so storage and tool behavior do not depend on the transport. The MCP specification describes Streamable HTTP and the backwards-compatibility path for HTTP+SSE in its [transport specification](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports). These decisions satisfy [accepted request R-001](requests.md#r-001--cross-platform-go-mcp-server).

## Per-user database

Use one persistent SQLite database per local OS user profile. Store it in the user's application data directory:

- Linux: `${XDG_DATA_HOME:-$HOME/.local/share}/pensieve/pensieve.db`.
- Windows: `%LOCALAPPDATA%\Pensieve\pensieve.db`.

This keeps the database out of the project directory and away from cache/config locations. This is one database per user profile on each machine; cross-device synchronization is a separate feature.

## Search results

`search_memory` returns 12 matches by default; when the caller supplies a limit, use that value instead. Its response includes `more_found`: `true` when at least one additional match exists beyond the returned results, and `false` otherwise. Each result includes its numeric FTS5 BM25 score; lower (more negative) scores rank higher. A category filter is an exact match that ignores letter case. When multiple tags are supplied, a memory matches if it has any one of them. The `query` field uses FTS5 query syntax; whitespace between phrases means implicit `AND`, and explicit FTS5 operators and phrases are supported. These behaviors satisfy [accepted requests R-003](requests.md#r-003--search-result-limit-indicator), [R-006](requests.md#r-006--case-insensitive-category-filtering), [R-007](requests.md#r-007--any-tag-search-filtering), [R-008](requests.md#r-008--fts5-search-query-syntax), and [R-009](requests.md#r-009--search-ranking-scores).

## Imported files

Store parsed or extracted text in sections with the available document metadata and provenance. Do not preserve a byte-for-byte copy of imported files.

## Memory categories

The `remember` tool accepts an optional category; uncategorized memories are valid. Preserve supplied category strings rather than restricting them to a fixed vocabulary. This satisfies [accepted request R-004](requests.md#r-004--optional-memory-category).

## Memory titles

The `remember` tool accepts an optional title; content is sufficient to create a memory. When no title is supplied, search results can identify it by section heading or snippet. This satisfies [accepted request R-005](requests.md#r-005--optional-memory-title).

## Record identifiers

Document and section IDs are stable string ULIDs, including in MCP tool inputs and outputs. SQLite may use its local integer `rowid` only for FTS5 indexing; it is not exposed as a record ID. This satisfies [accepted request R-010](requests.md#r-010--ulid-record-identifiers).

## Memory reads

`read_memory` returns stored provenance when available and the document's tags, along with the selected section's content and heading context. It also returns source positions with their units when available. This satisfies [accepted requests R-011](requests.md#r-011--provenance-in-memory-reads), [R-012](requests.md#r-012--tags-in-memory-reads), and [R-013](requests.md#r-013--source-positions-in-memory-reads).

## Memory writes

`remember` returns the created document ID and all created section IDs. This satisfies [accepted request R-014](requests.md#r-014--identifiers-returned-by-remember).

### Open decisions

- HTTP routes and listen address/port defaults for both HTTP transports.
- Authentication method and configuration for HTTP mode.
- How the executable and SQLite driver will be built and distributed for both operating systems.
