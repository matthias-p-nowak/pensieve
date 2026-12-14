package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/matthias-p-nowak/pensieve/internal/store"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// bearerTransport adds the static test credential to MCP client HTTP requests.
type bearerTransport struct {
	base  http.RoundTripper
	token string
}

// RoundTrip clones a request and adds its Bearer authorization header.
func (t bearerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header = request.Header.Clone()
	clone.Header.Set("Authorization", "Bearer "+t.token)
	return t.base.RoundTrip(clone)
}

// TestHTTPTransportsCallMCPTools checks real MCP calls over both HTTP transports.
func TestHTTPTransportsCallMCPTools(t *testing.T) {
	for _, transportName := range []string{"streamable-http-root", "streamable-http-mcp", "legacy-sse"} {
		t.Run(transportName, func(t *testing.T) {
			db, err := store.OpenAt(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			httpServer := httptest.NewServer(New(db).httpHandler("test-secret"))
			defer httpServer.Close()
			httpClient := &http.Client{Transport: bearerTransport{base: http.DefaultTransport, token: "test-secret"}}
			var transport mcp.Transport
			if strings.HasPrefix(transportName, "streamable-http") {
				endpoint := httpServer.URL + "/mcp"
				if transportName == "streamable-http-root" {
					endpoint = httpServer.URL
				}
				transport = &mcp.StreamableClientTransport{Endpoint: endpoint, HTTPClient: httpClient, DisableStandaloneSSE: true}
			} else {
				transport = &mcp.SSEClientTransport{Endpoint: httpServer.URL + "/sse", HTTPClient: httpClient}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			client := mcp.NewClient(&mcp.Implementation{Name: "pensieve-e2e", Version: "test"}, nil)
			session, err := client.Connect(ctx, transport, nil)
			if err != nil {
				t.Fatalf("connect MCP client: %v", err)
			}
			defer session.Close()
			remembered, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "remember", Arguments: map[string]any{"content": "A transportcheckword is saved for this MCP transport test."}})
			if err != nil {
				t.Fatalf("call remember: %v", err)
			}
			if remembered.IsError {
				t.Fatalf("remember returned tool error: %#v", remembered.Content)
			}
			var rememberOutput RememberOutput
			if err := decodeStructured(remembered.StructuredContent, &rememberOutput); err != nil {
				t.Fatalf("decode remember result: %v", err)
			}
			if rememberOutput.DocumentID == "" || len(rememberOutput.SectionIDs) != 1 {
				t.Fatalf("unexpected remember result: %#v", rememberOutput)
			}
			searched, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "search_memory", Arguments: map[string]any{"query": "transportcheckword"}})
			if err != nil {
				t.Fatalf("call search_memory: %v", err)
			}
			if searched.IsError {
				t.Fatalf("search returned tool error: %#v", searched.Content)
			}
			var searchOutput SearchOutput
			if err := decodeStructured(searched.StructuredContent, &searchOutput); err != nil {
				t.Fatalf("decode search result: %v", err)
			}
			if len(searchOutput.Results) != 1 || searchOutput.Results[0].SectionID != rememberOutput.SectionIDs[0] {
				t.Fatalf("unexpected search result: %#v", searchOutput)
			}
			read, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "read_memory", Arguments: map[string]any{"section_ids": rememberOutput.SectionIDs}})
			if err != nil {
				t.Fatalf("call read_memory: %v", err)
			}
			if read.IsError {
				t.Fatalf("read returned tool error: %#v", read.Content)
			}
			var readOutput ReadOutput
			if err := decodeStructured(read.StructuredContent, &readOutput); err != nil {
				t.Fatalf("decode read result: %v", err)
			}
			if len(readOutput.Sections) != 1 || readOutput.Sections[0].Content != "A transportcheckword is saved for this MCP transport test." {
				t.Fatalf("unexpected read result: %#v", readOutput)
			}
		})
	}
}

// decodeStructured converts an SDK structured result into the expected output type.
func decodeStructured(value any, target any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}
