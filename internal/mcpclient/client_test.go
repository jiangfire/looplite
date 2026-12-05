package mcpclient

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// stubGateway answers the MCP handshake and then hands the request to the
// supplied callback.
type stubGateway struct {
	reply func(w http.ResponseWriter, method string)
}

func (g stubGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var call struct {
		Method string `json:"method"`
	}
	_ = json.Unmarshal(body, &call)
	switch call.Method {
	case "initialize":
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
	case "notifications/initialized":
		w.WriteHeader(http.StatusAccepted)
	default:
		g.reply(w, call.Method)
	}
}

// startGateway runs a stub gateway and returns a client wired to it.
func startGateway(t *testing.T, reply func(w http.ResponseWriter, method string)) *Client {
	t.Helper()
	server := httptest.NewServer(stubGateway{reply: reply})
	t.Cleanup(server.Close)
	return New(server.URL, nil).WithTransport(server.Client().Transport)
}

func TestClientKeepsRemoteToolMetadataIntact(t *testing.T) {
	client := startGateway(t, func(w http.ResponseWriter, method string) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"stories_get","description":"get","inputSchema":{"type":"object","required":["id"]},"annotations":{"readOnlyHint":true}}]}}`))
	})
	tools, err := client.ListTools()
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools) != 1 {
		t.Fatalf("tool count = %d, want 1", len(tools))
	}
	tool := tools[0]
	if tool.Name != "stories_get" || tool.Description != "get" {
		t.Fatalf("tool metadata lost: %+v", tool)
	}
	if !json.Valid(tool.InputSchema) || !json.Valid(tool.Annotations) {
		t.Fatalf("raw schema payloads were mangled: %s / %s", tool.InputSchema, tool.Annotations)
	}
	var input map[string]any
	if err := json.Unmarshal(tool.InputSchema, &input); err != nil {
		t.Fatalf("input schema is not an object: %v", err)
	}
	if _, ok := input["required"]; !ok {
		t.Fatalf("input schema lost its required list: %s", tool.InputSchema)
	}
}

func TestCloneCopiesTransportAndSeparatesHeaders(t *testing.T) {
	roundTripper := &http.Transport{}
	client := New("http://example.invalid/mcp", map[string]string{"Authorization": "Bearer tok"}).WithTransport(roundTripper)

	clone := client.Clone(5 * time.Second)
	if clone == nil {
		t.Fatal("Clone returned nil")
	}
	if clone.roundTripper() != http.RoundTripper(roundTripper) {
		t.Fatal("clone dropped the explicit transport")
	}
	if clone.Header("Authorization") != "Bearer tok" {
		t.Fatalf("clone lost the auth header: %q", clone.Header("Authorization"))
	}

	clone.SetHeaders(map[string]string{"Authorization": "Bearer other"})
	if client.Header("Authorization") != "Bearer tok" {
		t.Fatalf("clone wrote into the original client: %q", client.Header("Authorization"))
	}
	if clone.http.Timeout != 5*time.Second {
		t.Fatalf("clone timeout = %s", clone.http.Timeout)
	}
	if client.http.Timeout == 5*time.Second {
		t.Fatal("clone timeout leaked into the original client")
	}
}

func TestCloneWithoutTimeoutKeepsTransport(t *testing.T) {
	roundTripper := &http.Transport{}
	client := New("http://example.invalid/mcp", nil).WithTransport(roundTripper)
	clone := client.Clone(0)
	if clone.roundTripper() != http.RoundTripper(roundTripper) {
		t.Fatal("clone without a timeout dropped the explicit transport")
	}
}

func TestEndpointNormalisationKeepsQueryAndDropsTrailingSlash(t *testing.T) {
	cases := map[string]string{
		"http://host/mcp/":                  "http://host/mcp",
		"http://host/mcp?company_from=acme": "http://host/mcp?company_from=acme",
		"http://user:pw@host/mcp":           "http://host/mcp",
		"not a url":                         "not a url",
	}
	for input, want := range cases {
		if got := canonicalEndpoint(input); got != want {
			t.Fatalf("canonicalEndpoint(%q) = %q, want %q", input, got, want)
		}
	}
}
