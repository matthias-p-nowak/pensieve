# MCP tool sketch

This sketches what an MCP client discovers and calls for Pensieve's three tools. The tool purposes follow [the MCP interface in the vision](vision.md#mcp-interface); field names and examples below are a draft. The client discovers the tools with `tools/list`, then invokes one with `tools/call`. The server returns tool results in the MCP result envelope.

The examples use `structuredContent` for machine-readable data and also include the same JSON in a text content block for clients that only consume text. The server exposes these same tools over stdio, Streamable HTTP, and legacy HTTP+SSE.

## What the client discovers

The `tools/list` response contains definitions like these:

```json
{
  "tools": [
    {
      "name": "search_memory",
      "description": "Search saved memories for facts, ideas, plans, experiences, or skills. Use when needed information is missing from the current context. Returns short matches; call read_memory to get full content.",
      "inputSchema": {
        "type": "object",
        "properties": {
          "query": { "type": "string", "description": "An FTS5 query. Space-separated phrases mean AND; FTS5 operators and quoted phrases are supported." },
          "category": { "type": "string", "description": "Optional exact category filter; matching ignores letter case." },
          "tags": { "type": "array", "items": { "type": "string" }, "description": "Return memories matching any of these tags." },
          "limit": { "type": "integer", "minimum": 1, "default": 12, "description": "Maximum matches to return; uses the supplied value or defaults to 12." }
        },
        "required": ["query"]
      }
    },
    {
      "name": "read_memory",
      "description": "Read the full text of one or more memories returned by search_memory. Provide their section IDs. Optionally include child or neighboring sections for context.",
      "inputSchema": {
        "type": "object",
        "properties": {
          "section_ids": { "type": "array", "items": { "type": "string" }, "minItems": 1, "description": "Stable section IDs from search results." },
          "include_children": { "type": "boolean", "default": false },
          "include_neighbors": { "type": "boolean", "default": false }
        },
        "required": ["section_ids"]
      }
    },
    {
      "name": "remember",
      "description": "Save information for future conversations. Store the supplied text as a memory; a saved thought or search result is not automatically a verified fact.",
      "inputSchema": {
        "type": "object",
        "properties": {
          "content": { "type": "string", "description": "Text or Markdown to remember." },
          "title": { "type": "string", "description": "Optional short title." },
          "category": { "type": "string", "description": "Optional category, such as fact, idea, plan, thought, search_result, experience, or skill." },
          "tags": { "type": "array", "items": { "type": "string" } },
          "provenance": { "type": "string", "description": "Optional source, such as a URL, file, or conversation." }
        },
        "required": ["content"]
      }
    }
  ]
}
```

## Example calls and results

### Search

Client call:

```json
{
  "jsonrpc": "2.0",
  "id": 12,
  "method": "tools/call",
  "params": {
    "name": "search_memory",
    "arguments": { "query": "sqlite fts5", "category": "fact", "limit": 2 }
  }
}
```

Result data (also returned as a JSON text content block). `more_found` means another match exists beyond the requested limit:

```json
{
  "results": [
    {
      "section_id": "01ARZ3NDEKTSV4RRFFQ69G5FAV",
      "document_id": "01ARZ3NDEKTSV4RRFFQ69G5FAW",
      "title": "SQLite notes",
      "heading": "Full-text search",
      "category": "fact",
      "snippet": "SQLite includes FTS5 for full-text indexing and search.",
      "score": -1.42
    },
    {
      "section_id": "01ARZ3NDEKTSV4RRFFQ69G5FAX",
      "document_id": "01ARZ3NDEKTSV4RRFFQ69G5FAY",
      "title": "Search design",
      "heading": "SQLite indexing",
      "category": "idea",
      "snippet": "FTS5 can index text for keyword search.",
      "score": 1.17
    }
  ],
  "more_found": true
}
```

Each result gives the client a stable section ID to pass to `read_memory`; the snippet is for selection, not a replacement for the original text. `score` is the FTS5 BM25 score, where lower (more negative) values rank higher.

### Read

Client call:

```json
{
  "jsonrpc": "2.0",
  "id": 13,
  "method": "tools/call",
  "params": {
    "name": "read_memory",
    "arguments": { "section_ids": ["01ARZ3NDEKTSV4RRFFQ69G5FAV"] }
  }
}
```

Result data (also returned as a JSON text content block):

```json
{
  "sections": [
    {
      "section_id": "01ARZ3NDEKTSV4RRFFQ69G5FAV",
      "document_id": "01ARZ3NDEKTSV4RRFFQ69G5FAW",
      "title": "SQLite notes",
      "heading_path": ["Database", "Full-text search"],
      "category": "fact",
      "tags": ["sqlite", "search"],
      "provenance": "https://example.org/sqlite-notes",
      "source_start": 42,
      "source_end": 48,
      "source_position_unit": "line",
      "content": "SQLite includes FTS5 for full-text indexing and search."
    }
  ]
}
```

### Remember

Client call:

```json
{
  "jsonrpc": "2.0",
  "id": 14,
  "method": "tools/call",
  "params": {
    "name": "remember",
    "arguments": {
      "content": "SQLite FTS5 is enabled in our Go spike with the sqlite_fts5 build tag.",
      "category": "fact",
      "tags": ["sqlite", "golang"],
      "provenance": "Go FTS5 spike"
    }
  }
}
```

Result data (also returned as a JSON text content block):

```json
{
  "document_id": "01ARZ3NDEKTSV4RRFFQ69G5FAX",
  "section_ids": ["01ARZ3NDEKTSV4RRFFQ69G5FAY"]
}
```

## Proposed storage tables

Keep document metadata separate from searchable text sections. A remembered entry is one document with one section; an imported document can have several sections. This is a v1 sketch, not a finalized migration.

```sql
CREATE TABLE documents (
  id          TEXT PRIMARY KEY, -- stable ULID
  title       TEXT,
  category    TEXT,
  provenance  TEXT,
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
);

CREATE TABLE sections (
  id                   TEXT PRIMARY KEY, -- stable ULID
  document_id          TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
  ordinal              INTEGER NOT NULL,
  heading              TEXT,
  heading_level        INTEGER,
  parent_section_id    TEXT REFERENCES sections(id),
  body                 TEXT NOT NULL,
  source_start          INTEGER,
  source_end            INTEGER,
  source_position_unit  TEXT,
  UNIQUE(document_id, ordinal)
);

CREATE TABLE document_tags (
  document_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
  tag         TEXT NOT NULL,
  PRIMARY KEY(document_id, tag)
);
```

`provenance` is a single optional source description: it can contain a URL, file path, conversation context, or another attribution. Keep `created_at` and update `updated_at` on edits; store both in UTC. Omit `revision` initially: define version and conflict tracking when the synchronization design is settled.

Use `sections_fts`, an external-content FTS5 index over section headings and bodies, with SQLite's local integer `rowid` as its mapping. Maintain it transactionally as sections are inserted, changed, or deleted. Search joins section matches to documents for title and category; tags use `document_tags`.

For imported files, store parsed or extracted section text and available metadata/provenance; exact byte-for-byte source preservation is not required.

## Status

The interface and storage choices above record the current agreed plan. They are not implementation behavior until built and reflected in `docs/architecture.md`.
