# Accepted requests

## R-001 — Cross-platform Go MCP server

Build Pensieve as a Go MCP server that runs on Windows and Linux. Running `pensieve` with no subcommand starts MCP over stdin/stdout. Running `pensieve serve` starts HTTP mode, which must support both Streamable HTTP and the legacy HTTP+SSE transport for client compatibility. See [design](design.md#server-and-transports) for the normalized design direction and remaining open transport choices.

## R-002 — Per-user database

Maintain one persistent SQLite database per local OS user profile. Use the platform's user application-data directory as its default location; see [design](design.md#per-user-database) for the platform paths.

## R-003 — Search result limit indicator

`search_memory` returns 12 results by default; a caller-supplied limit overrides that default. It includes `more_found` to indicate whether additional matches exist beyond the returned results. See [design](design.md#search-results) for response semantics.

## R-004 — Optional memory category

The `remember` tool allows a memory to be saved without a category. See [design](design.md#memory-categories) for the normalized design.

## R-005 — Optional memory title

The `remember` tool allows a memory to be saved without a supplied title. See [design](design.md#memory-titles) for the normalized design.

## R-006 — Case-insensitive category filtering

`search_memory` compares the category filter without regard to letter case, while otherwise requiring an exact category match. See [design](design.md#search-results) for the normalized behavior.

## R-007 — Any-tag search filtering

When `search_memory` receives multiple tags, a memory matches if it has at least one requested tag. See [design](design.md#search-results) for the normalized behavior.

## R-008 — FTS5 search query syntax

`search_memory.query` uses FTS5 query syntax. Space-separated phrases use FTS5's implicit `AND`; callers may also use FTS5 operators and phrases. See [design](design.md#search-results) for the normalized behavior.

## R-009 — Search ranking scores

Each `search_memory` result includes a numeric FTS5 BM25 ranking score. See [design](design.md#search-results) for score interpretation.

## R-010 — ULID record identifiers

Document and section identifiers exposed to MCP clients are stable string ULIDs. See [design](design.md#record-identifiers) for the normalized design.

## R-011 — Provenance in memory reads

`read_memory` returns stored provenance when available. See [design](design.md#memory-reads) for the normalized response behavior.

## R-012 — Tags in memory reads

`read_memory` returns the document's tags with each selected section. See [design](design.md#memory-reads) for the normalized response behavior.

## R-013 — Source positions in memory reads

`read_memory` returns each section's source position and unit when available. See [design](design.md#memory-reads) for the normalized response behavior.

## R-014 — Identifiers returned by remember

`remember` returns both the created document ID and its section IDs. See [design](design.md#memory-writes) for the normalized response behavior.

## R-015 — Bearer-protected HTTP access

`pensieve serve` supports remote access and requires Bearer authorization for HTTP MCP requests. See [design](design.md#server-and-transports) for listener defaults and the remaining token provisioning choice.

## R-016 — Static Bearer token

HTTP Bearer authorization uses a statically configured shared token rather than an OAuth authorization server. See [design](design.md#server-and-transports) for the remaining secret configuration choice.

## R-017 — Bearer token in global config

Store the static Bearer token in Pensieve's per-user global configuration file, not in project-local configuration. See [design](design.md#server-and-transports) for the path and format.

## R-018 — Generate token on first HTTP start

If the global config has no Bearer token, `pensieve serve` generates a random token, saves it in the config, and prints it once for the user to copy into the MCP client. See [design](design.md#server-and-transports) for details.
