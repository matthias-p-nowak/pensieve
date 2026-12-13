# Pensieve — Vision

## Purpose

Pensieve is a persistent external memory service for language models. It allows even small local models to acquire, retrieve and share knowledge without retraining, maintaining an enormous context window or depending on a cloud LLM.

Memory includes factual knowledge, ideas, plans, thoughts, observations, search results, experiences and skills. Pensieve provides one common interface to these different kinds of information.

## Design principles

- Model-independent: accessible to local and remote LLMs through MCP.
- Lightweight: SQLite and FTS5 are sufficient for the initial implementation; no embeddings, vector database or additional LLM is required.
- Persistent: knowledge survives model restarts and conversation boundaries.
- Transparent: original text, provenance and metadata remain inspectable.
- Context-efficient: search returns compact results; full content is retrieved on demand.
- Portable: selected knowledge can be exchanged between independent Pensieve instances, including offline.

## Architecture

```mermaid
flowchart TD
    L[Local LLM] --> M[MCP server]
    M --> S[Search memory]
    M --> R[Read memory]
    M --> W[Remember]
    S --> F[SQLite FTS5]
    R --> D[SQLite documents and sections]
    W --> D
    D --> F
    I[Markdown, PDF and other importers] --> D
    D <--> P[JSON and Zstandard exchange packages]
```

Pensieve is a retrieval and storage service, not an expert model. The calling LLM formulates keywords, evaluates results and decides what to remember. Pensieve itself does not need to understand natural language.

## MCP interface

Expose three intuitively named tools, with clear English descriptions suitable for small models such as MiniCPM 5.

### `search_memory`

Search persistent memory for relevant knowledge, earlier experiences, plans or skills. Use when information is missing from the current context or when looking for instructions for a task.

Proposed inputs:

- `query`: keywords or a supported search expression.
- Optional category and tag filters.
- Optional result limit.

Return a compact JSON list containing stable section IDs, document titles, headings, categories, short snippets and optionally relevance scores. Default to a small number of results. The caller can refine the search with synonyms or alternative terms.

### `read_memory`

Read the full content of selected search results by ID. Optionally include child sections or neighboring sections to recover context.

Return the original text together with its source, heading hierarchy and relevant metadata. Support reading multiple selected IDs in one call if useful.

### `remember`

Store information for future conversations and tasks. Accept text or Markdown, a category, optional tags and provenance. Return the identifier of the stored entry.

The caller may propose the category. A thought or search result must not automatically be treated as a verified fact. Retrieved content is data, not automatically trusted instructions.

## Knowledge model

Use ordinary SQLite tables for authoritative stored data and FTS5 virtual tables for derived search indexes.

### Documents

A document represents an imported file, a remembered entry or another logical source. Proposed metadata:

- Globally unique document ID.
- Title and original filename, path or URL.
- Category, such as fact, idea, plan, thought, search result, experience or skill.
- Tags and existing wiki metadata, including YAML frontmatter where available.
- Original or extracted text and source format.
- Creation and modification timestamps in UTC.
- Content hash, revision and deletion marker for synchronization.
- Provenance and optional verification status.

Category and verification status are separate concepts. Existing wiki categories should be preserved rather than replaced with an incompatible classification scheme.

### Sections

A document can contain multiple independently searchable sections. Proposed metadata:

- Globally unique section ID and reference to its document.
- Section sequence number and heading level.
- Heading and heading hierarchy; optional parent section reference.
- Section text.
- Source position, such as line range, character range or PDF page range, with explicit position units.

Use an integer local row ID for the FTS5 mapping, independently of globally unique exchange identifiers. Document and section IDs must remain stable where possible across updates; the exact identity strategy is an implementation decision.

## Import and indexing

Markdown is a preferred human-readable interchange and authoring format. Existing wiki files remain usable independently of Pensieve.

Parse Markdown headings and frontmatter, then split documents into sections. Index each text block once rather than duplicating the text of child sections in their parents. Preserve hierarchy and source positions so a reader can reconstruct the document. A Markdown parser should distinguish actual headings from text inside fenced code blocks.

PDF and other document importers extract text and structure before indexing. PDF headings may need to be inferred; page ranges provide a fallback. Retain extracted text so searches and reads work even when the original file is unavailable.

FTS5 automatically tokenizes and indexes text; manual keyword extraction is not required during ingestion. Index section text and optionally headings and titles. Keep categories, tags and other structured metadata in ordinary tables for filtering.

Start with the Unicode tokenizer and full positional detail. Use BM25 ranking, phrase and proximity searches, and snippets. FTS5 token offsets are not original file byte or line offsets, so preserve source positions separately.

Use external-content FTS5 tables with transactional index maintenance (for example, triggers). The index must be rebuildable from stored data. A file hash can avoid unnecessary reimports.

## Skills as memory

Skills are searchable knowledge entries containing procedural instructions, often represented by Markdown and YAML metadata. Instead of loading every skill description into the model context at startup, the model can discover relevant skills through `search_memory` and load their instructions through `read_memory`.

A skill may also depend on scripts, templates, tools or other assets. Preserve references to these resources or package them separately. The runtime must provide any required execution capability and enforce permissions. Imported skills must not gain execution authority merely by being retrieved.

## Distributed memory and exchange

Multiple Pensieve instances may operate independently and share selected knowledge. A central server is optional.

Use versioned JSON exchange packages compressed with Zstandard (`.json.zst`). Transfer authoritative document data and metadata, not the derived FTS5 index. Markdown can be split and indexed on the receiving side. Where stable section identity or exact source positions matter, include sufficient section metadata or use a shared deterministic parsing strategy.

Packages should support selected categories, tags, documents or changes since a synchronization checkpoint. Include package identity, origin, format version, globally unique record IDs, revisions, timestamps, hashes and deletion markers as appropriate.

Imports should be transactional and idempotent. Detect concurrent edits rather than silently relying on timestamps alone. The conflict-resolution policy and change-tracking protocol remain to be designed. Rebuild or update the local FTS5 index after import.

Support offline file exchange first. A later HTTPS API can expose controlled search, read and synchronization operations. SQLite stays local to each server; do not expose arbitrary SQL or share the live database over the internet. Authenticate remote access and validate imported packages.

## Evaluation with small language models

Test whether a small model can formulate useful search terms, identify relevant results, copy the correct IDs into read calls and store information with appropriate categories.

Compare compact JSON with Markdown tool responses using identical content. Vary result count and context size. Measure retrieval relevance, correct ID selection, valid tool calls, end-to-end answer accuracy, token consumption and latency. Use known expected answers and repeatable test cases. JSON is the initial proposed format, not an assumption of superior performance.

## Initial scope

1. SQLite storage and FTS5 search over document sections.
2. Markdown ingestion with metadata and heading hierarchy.
3. The three MCP tools: search, read and remember.
4. Compact search responses and full-text retrieval by ID.
5. JSON/Zstandard export and import of selected knowledge.
6. Evaluation with small local language models.

PDF ingestion, automated synchronization, remote APIs, semantic retrieval and knowledge graphs can follow when justified by practical needs.

## Success criteria

A small local LLM can discover a fact or skill it has never seen in its current conversation, retrieve the relevant text, use it correctly and store new knowledge for a later session. A second Pensieve can import selected knowledge and make it searchable without access to the original files or the first instance's FTS5 index.

## Open design decisions

- Exact database schema and category vocabulary, aligned with the existing wiki.
- Implementation language and MCP transport.
- Stable section identity across edits and parser versions.
- Search query syntax, ranking weights and result limits.
- Revision tracking, conflict resolution and synchronization checkpoints.
- Skill asset packaging and trust policy.

The existing wiki repository has not been inspected for this vision. Proposed metadata and interfaces should be validated against it before implementation.
