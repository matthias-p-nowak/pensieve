package server

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/matthias-p-nowak/pensieve/internal/store"
)

// TestMemoryToolsCoversRememberSearchAndContextReads checks core tool behavior.
func TestMemoryToolsCoversRememberSearchAndContextReads(t *testing.T) {
	db, err := store.OpenAt(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := New(db)
	ctx := context.Background()
	content := "# Root\nroot markerword\n## Child\nchild markerword\n## Sibling\nsibling text\n# Next\nnext text"
	_, remembered, err := s.remember(ctx, nil, RememberInput{Content: content, Category: "Fact", Tags: []string{"go"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(remembered.SectionIDs) != 4 {
		t.Fatalf("got %d section IDs, want 4", len(remembered.SectionIDs))
	}
	_, found, err := s.search(ctx, nil, SearchInput{Query: "markerword", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(found.Results) != 1 || !found.MoreFound {
		t.Fatalf("unexpected search result: %#v", found)
	}
	_, children, err := s.read(ctx, nil, ReadInput{SectionIDs: []string{remembered.SectionIDs[0]}, IncludeChildren: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(children.Sections) != 3 {
		t.Fatalf("child read returned %d sections, want 3", len(children.Sections))
	}
	_, neighbors, err := s.read(ctx, nil, ReadInput{SectionIDs: []string{remembered.SectionIDs[1]}, IncludeNeighbors: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(neighbors.Sections) != 3 {
		t.Fatalf("neighbor read returned %d sections, want 3", len(neighbors.Sections))
	}
	if got := neighbors.Sections[0].HeadingPath; len(got) != 2 || got[0] != "Root" || got[1] != "Child" {
		t.Fatalf("unexpected heading path: %#v", got)
	}
}

// TestHTTPBearerAndCORS covers MCP auth and permissive browser preflight behavior.
func TestHTTPBearerAndCORS(t *testing.T) {
	db, err := store.OpenAt(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	handler := New(db).httpHandler("secret")
	request := httptest.NewRequest(http.MethodGet, "http://pensieve.local/mcp", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d", response.Code)
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("origin without request header = %q", got)
	}
	request = httptest.NewRequest(http.MethodGet, "http://pensieve.local/mcp", nil)
	request.Header.Set("Authorization", "Bearer secret")
	request.Header.Set("Origin", "https://any-browser.example")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code == http.StatusUnauthorized {
		t.Fatal("valid bearer token from a browser origin was rejected")
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "https://any-browser.example" {
		t.Fatalf("reflected origin = %q", got)
	}
	if got := response.Header().Get("Vary"); got != "Origin" {
		t.Fatalf("Vary = %q", got)
	}
	if got := response.Header().Get("Access-Control-Expose-Headers"); got != "Mcp-Session-Id" {
		t.Fatalf("exposed headers = %q", got)
	}
	if got := response.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("credential allowance = %q", got)
	}
	request = httptest.NewRequest(http.MethodOptions, "http://pensieve.local/", nil)
	request.Header.Set("Origin", "http://192.168.1.20:3000")
	request.Header.Set("Access-Control-Request-Method", "POST")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d", response.Code)
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "http://192.168.1.20:3000" {
		t.Fatalf("preflight origin = %q", got)
	}
	if got := response.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("preflight credential allowance = %q", got)
	}
	if got := response.Header().Get("Access-Control-Allow-Methods"); got != "GET, POST, DELETE, OPTIONS" {
		t.Fatalf("allowed methods = %q", got)
	}
	if got := response.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Authorization") || !strings.Contains(got, "Mcp-Session-Id") {
		t.Fatalf("allowed headers = %q", got)
	}
	if response.Body.Len() != 0 {
		t.Fatalf("preflight response body = %q", response.Body.String())
	}
	if response.Header().Get("WWW-Authenticate") != "" {
		t.Fatal("preflight should not invoke Bearer authentication")
	}
}

// TestHTTPServerStopsOnContextCancellation checks graceful listener shutdown.
func TestHTTPServerStopsOnContextCancellation(t *testing.T) {
	db, err := store.OpenAt(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- New(db).serveHTTP(ctx, listener, "secret") }()
	request, err := http.NewRequest(http.MethodGet, "http://"+listener.Addr().String()+"/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer secret")
	client := http.Client{Timeout: 2 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		cancel()
		t.Fatalf("server did not accept request: %v", err)
	}
	response.Body.Close()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("server shutdown returned error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("server did not stop after context cancellation")
	}
}
