// Package server exposes Pensieve's storage operations as MCP tools.
package server

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/matthias-p-nowak/pensieve/internal/markdown"
	"github.com/matthias-p-nowak/pensieve/internal/store"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/oklog/ulid/v2"
)

// Server binds one SQLite store to the MCP tool set.
type Server struct {
	db  *store.DB
	mcp *mcp.Server
}

// New creates the MCP server and registers the three memory tools.
func New(db *store.DB) *Server {
	s := &Server{db: db}
	s.mcp = mcp.NewServer(&mcp.Implementation{Name: "pensieve", Version: "0.1.0"}, &mcp.ServerOptions{Logger: slog.Default()})
	mcp.AddTool(s.mcp, &mcp.Tool{Name: "search_memory", Description: "Search Pensieve's persistent, cross-conversation memory for saved information that may help answer the user, especially their preferences, plans, past experiences, or earlier discussions. The store is not limited to the current conversation. For a search, use a few distinctive words from the user's wording or known memory; do not add guessed qualifiers. Space-separated query terms are ANDed, so extra words can hide a match. If there are no results, retry with fewer or different terms. No results for one query do not mean the store has no memories. For general or time-sensitive facts, use your knowledge or web search unless saved user context may help. Use read_memory to retrieve full selected results."}, s.search)
	mcp.AddTool(s.mcp, &mcp.Tool{Name: "read_memory", Description: "Read full memory sections by their stable section IDs."}, s.read)
	mcp.AddTool(s.mcp, &mcp.Tool{Name: "remember", Description: "Save the supplied text in Pensieve's persistent memory so it remains available in future conversations; memory is not limited to the current session. A memory is stored only when this tool call succeeds."}, s.remember)
	return s
}

// Run serves a single MCP client over stdin and stdout.
func (s *Server) Run(ctx context.Context) error { return s.mcp.Run(ctx, &mcp.StdioTransport{}) }

// Serve listens for Streamable HTTP and legacy HTTP+SSE MCP clients.
func (s *Server) Serve(ctx context.Context, addr, token string) error {
	host, _, splitErr := net.SplitHostPort(addr)
	if splitErr != nil {
		return splitErr
	}
	a := net.ParseIP(host)
	if a != nil && !a.IsLoopback() && token == "" {
		return errors.New("HTTP bearer token is required")
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	return s.serveHTTP(ctx, listener, token)
}

// httpHandler builds the authenticated Streamable HTTP and legacy SSE endpoints.
func (s *Server) httpHandler(token string) http.Handler {
	check := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scheme, supplied, ok := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
			auth := strings.TrimSpace(supplied)
			if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" || len(auth) != len(token) || subtle.ConstantTimeCompare([]byte(auth), []byte(token)) != 1 {
				slog.Warn("rejected unauthenticated MCP request", "method", r.Method, "path", r.URL.Path)
				w.Header().Set("WWW-Authenticate", "Bearer")
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	stream := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s.mcp }, nil)
	sse := mcp.NewSSEHandler(func(*http.Request) *mcp.Server { return s.mcp }, nil)
	mux := http.NewServeMux()
	mux.Handle("/{$}", corsMiddleware(check(stream)))
	mux.Handle("/mcp", corsMiddleware(check(stream)))
	mux.Handle("/sse", corsMiddleware(check(sse)))
	mux.Handle("/message", corsMiddleware(check(sse)))
	return mux
}

// corsMiddleware permits browser requests from any origin and handles preflight.
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		responseOrigin := "*"
		if origin != "" {
			responseOrigin = origin
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		w.Header().Set("Access-Control-Allow-Origin", responseOrigin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, Last-Event-ID, Mcp-Protocol-Version, Mcp-Session-Id")
		w.Header().Set("Access-Control-Expose-Headers", "Mcp-Session-Id")
		w.Header().Set("Vary", "Origin")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// serveHTTP serves MCP endpoints on a listener and shuts down when ctx ends.
func (s *Server) serveHTTP(ctx context.Context, listener net.Listener, token string) error {
	httpServer := &http.Server{Handler: s.httpHandler(token), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	slog.Info("Pensieve HTTP server listening", "address", listener.Addr().String())
	serveDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			slog.Info("shutting down HTTP server")
			if err := httpServer.Shutdown(shutdownCtx); err != nil {
				slog.Warn("graceful shutdown timed out", "error", err)
				_ = httpServer.Close()
			}
		case <-serveDone:
		}
	}()
	err := httpServer.Serve(listener)
	close(serveDone)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// SearchInput contains FTS query and optional metadata filters.
type SearchInput struct {
	Query    string   `json:"query" jsonschema:"FTS5 query expression. Use a few distinctive words from the user's wording or known memory; do not add guessed qualifiers. Space-separated terms are AND, so extra words can hide matches. Retry with fewer or different terms if there are no matches."`
	Category string   `json:"category,omitempty" jsonschema:"Exact case-insensitive category filter"`
	Tags     []string `json:"tags,omitempty" jsonschema:"Match memories with any listed tag"`
	Limit    int      `json:"limit,omitempty" jsonschema:"Maximum results; defaults to 12"`
}

// SearchResult is one compact section search match.
type SearchResult struct {
	SectionID  string  `json:"section_id"`
	DocumentID string  `json:"document_id"`
	Title      string  `json:"title,omitempty"`
	Heading    string  `json:"heading,omitempty"`
	Category   string  `json:"category,omitempty"`
	Snippet    string  `json:"snippet"`
	Score      float64 `json:"score"`
}

// SearchOutput contains matches and the pagination indicator.
type SearchOutput struct {
	Results   []SearchResult `json:"results"`
	MoreFound bool           `json:"more_found"`
}

// search runs an FTS5 ranked query and fetches one extra result for more_found.
func (s *Server) search(ctx context.Context, _ *mcp.CallToolRequest, in SearchInput) (*mcp.CallToolResult, SearchOutput, error) {
	limit := in.Limit
	if limit == 0 {
		limit = 12
	}
	if limit < 1 || limit > 500 {
		return nil, SearchOutput{}, fmt.Errorf("limit must be between 1 and 500")
	}
	query := `SELECT sec.id,d.id,COALESCE(d.title,''),COALESCE(sec.heading,''),COALESCE(d.category,''),snippet(sections_fts,1,'','',' … ',18),bm25(sections_fts) FROM sections_fts JOIN sections sec ON sec.rowid=sections_fts.rowid JOIN documents d ON d.id=sec.document_id WHERE sections_fts MATCH ?`
	args := []any{in.Query}
	if in.Category != "" {
		query += ` AND lower(d.category)=lower(?)`
		args = append(args, in.Category)
	}
	if len(in.Tags) > 0 {
		marks := strings.TrimRight(strings.Repeat("?,", len(in.Tags)), ",")
		query += ` AND EXISTS(SELECT 1 FROM document_tags dt WHERE dt.document_id=d.id AND dt.tag IN (` + marks + `))`
		for _, t := range in.Tags {
			args = append(args, t)
		}
	}
	query += ` ORDER BY bm25(sections_fts) LIMIT ?`
	args = append(args, limit+1)
	rows, err := s.db.SQL.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, SearchOutput{}, err
	}
	defer rows.Close()
	out := SearchOutput{Results: []SearchResult{}}
	for rows.Next() {
		var x SearchResult
		if err := rows.Scan(&x.SectionID, &x.DocumentID, &x.Title, &x.Heading, &x.Category, &x.Snippet, &x.Score); err != nil {
			return nil, out, err
		}
		if len(out.Results) == limit {
			out.MoreFound = true
			break
		}
		out.Results = append(out.Results, x)
	}
	return nil, out, rows.Err()
}

// ReadInput lists the requested section IDs.
type ReadInput struct {
	SectionIDs       []string `json:"section_ids" jsonschema:"Stable section IDs to read"`
	IncludeChildren  bool     `json:"include_children,omitempty" jsonschema:"Include descendant sections"`
	IncludeNeighbors bool     `json:"include_neighbors,omitempty" jsonschema:"Include immediately adjacent sections"`
}

// MemorySection contains full section text and document metadata.
type MemorySection struct {
	SectionID          string   `json:"section_id"`
	DocumentID         string   `json:"document_id"`
	Title              string   `json:"title,omitempty"`
	HeadingPath        []string `json:"heading_path"`
	Category           string   `json:"category,omitempty"`
	Tags               []string `json:"tags"`
	Provenance         string   `json:"provenance,omitempty"`
	SourceStart        *int     `json:"source_start,omitempty"`
	SourceEnd          *int     `json:"source_end,omitempty"`
	SourcePositionUnit string   `json:"source_position_unit,omitempty"`
	Content            string   `json:"content"`
}

// ReadOutput returns selected full sections.
type ReadOutput struct {
	Sections []MemorySection `json:"sections"`
}

// read returns each requested section with its document tags and provenance.
func (s *Server) read(ctx context.Context, _ *mcp.CallToolRequest, in ReadInput) (*mcp.CallToolResult, ReadOutput, error) {
	out := ReadOutput{Sections: []MemorySection{}}
	ids, err := s.expandReadIDs(ctx, in)
	if err != nil {
		return nil, out, err
	}
	for _, id := range ids {
		var x MemorySection
		var heading, cat, prov sql.NullString
		var start, end sql.NullInt64
		var unit sql.NullString
		err := s.db.SQL.QueryRowContext(ctx, `SELECT sec.id,d.id,COALESCE(d.title,''),sec.heading, d.category,d.provenance,sec.source_start,sec.source_end,sec.source_position_unit,sec.body FROM sections sec JOIN documents d ON d.id=sec.document_id WHERE sec.id=?`, id).Scan(&x.SectionID, &x.DocumentID, &x.Title, &heading, &cat, &prov, &start, &end, &unit, &x.Content)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, out, err
		}
		pathRows, err := s.db.SQL.QueryContext(ctx, `WITH RECURSIVE path(id,heading,parent_section_id,depth) AS (SELECT id,heading,parent_section_id,0 FROM sections WHERE id=? UNION ALL SELECT p.id,p.heading,p.parent_section_id,path.depth+1 FROM sections p JOIN path ON p.id=path.parent_section_id) SELECT heading FROM path WHERE heading IS NOT NULL ORDER BY depth DESC`, id)
		if err != nil {
			return nil, out, err
		}
		for pathRows.Next() {
			var h string
			if err := pathRows.Scan(&h); err != nil {
				pathRows.Close()
				return nil, out, err
			}
			x.HeadingPath = append(x.HeadingPath, h)
		}
		pathRows.Close()
		if cat.Valid {
			x.Category = cat.String
		}
		if prov.Valid {
			x.Provenance = prov.String
		}
		if start.Valid {
			n := int(start.Int64)
			x.SourceStart = &n
		}
		if end.Valid {
			n := int(end.Int64)
			x.SourceEnd = &n
		}
		if unit.Valid {
			x.SourcePositionUnit = unit.String
		}
		rows, err := s.db.SQL.QueryContext(ctx, `SELECT tag FROM document_tags WHERE document_id=? ORDER BY tag`, x.DocumentID)
		if err != nil {
			return nil, out, err
		}
		for rows.Next() {
			var tag string
			if err := rows.Scan(&tag); err != nil {
				rows.Close()
				return nil, out, err
			}
			x.Tags = append(x.Tags, tag)
		}
		rows.Close()
		if x.Tags == nil {
			x.Tags = []string{}
		}
		out.Sections = append(out.Sections, x)
	}
	return nil, out, nil
}

// expandReadIDs adds immediate neighbors and all descendants requested by the caller.
func (s *Server) expandReadIDs(ctx context.Context, in ReadInput) ([]string, error) {
	ids := make([]string, 0, len(in.SectionIDs))
	seen := make(map[string]bool)
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, id := range in.SectionIDs {
		add(id)
		var document string
		var ordinal int
		err := s.db.SQL.QueryRowContext(ctx, `SELECT document_id,ordinal FROM sections WHERE id=?`, id).Scan(&document, &ordinal)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		if in.IncludeNeighbors {
			rows, err := s.db.SQL.QueryContext(ctx, `SELECT id FROM sections WHERE document_id=? AND ordinal IN (?,?) ORDER BY ordinal`, document, ordinal-1, ordinal+1)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var found string
				if err := rows.Scan(&found); err != nil {
					rows.Close()
					return nil, err
				}
				add(found)
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			rows.Close()
		}
		if in.IncludeChildren {
			rows, err := s.db.SQL.QueryContext(ctx, `WITH RECURSIVE descendants(id,ordinal) AS (SELECT id,ordinal FROM sections WHERE parent_section_id=? UNION ALL SELECT s.id,s.ordinal FROM sections s JOIN descendants d ON s.parent_section_id=d.id) SELECT id FROM descendants ORDER BY ordinal`, id)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var found string
				if err := rows.Scan(&found); err != nil {
					rows.Close()
					return nil, err
				}
				add(found)
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			rows.Close()
		}
	}
	return ids, nil
}

// RememberInput contains a new memory's text and metadata.
type RememberInput struct {
	Content    string   `json:"content" jsonschema:"Text or Markdown to save"`
	Title      string   `json:"title,omitempty"`
	Category   string   `json:"category,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	Provenance string   `json:"provenance,omitempty"`
}

// RememberOutput returns IDs assigned to a created document and section.
type RememberOutput struct {
	DocumentID string   `json:"document_id"`
	SectionIDs []string `json:"section_ids"`
}

// remember saves the submitted content as one searchable section.
func (s *Server) remember(ctx context.Context, _ *mcp.CallToolRequest, in RememberInput) (*mcp.CallToolResult, RememberOutput, error) {
	if strings.TrimSpace(in.Content) == "" {
		return nil, RememberOutput{}, fmt.Errorf("content must not be empty")
	}
	blocks := markdown.Split(in.Content)
	docID := ulid.Make().String()
	ids := make([]string, len(blocks))
	for i := range ids {
		ids[i] = ulid.Make().String()
	}
	doc := store.Document{ID: docID, Title: in.Title, Category: in.Category, Provenance: in.Provenance, CreatedAt: store.Now(), UpdatedAt: store.Now(), Tags: in.Tags, Sections: make([]store.Section, 0, len(blocks))}
	for i, block := range blocks {
		var parentID string
		if block.Parent >= 0 && block.Parent < i {
			parentID = ids[block.Parent]
		}
		doc.Sections = append(doc.Sections, store.Section{ID: ids[i], Ordinal: i, Heading: block.Heading, HeadingLevel: block.Level, ParentSectionID: parentID, Body: block.Body, SourceStart: &block.Start, SourceEnd: &block.End, SourcePositionUnit: "line"})
	}
	if err := s.db.InsertDocument(ctx, doc); err != nil {
		return nil, RememberOutput{}, err
	}
	return nil, RememberOutput{DocumentID: docID, SectionIDs: ids}, nil
}
