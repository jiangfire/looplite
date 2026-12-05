package mcpclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// versionAwareGateway records every protocol version it was asked to speak
// and can refuse the newest one.
type versionAwareGateway struct {
	offered    []string
	refuseTop  bool
	toolResult map[string]any
}

func (g *versionAwareGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var call struct {
		ID     int64          `json:"id"`
		Method string         `json:"method"`
		Params map[string]any `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&call); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch call.Method {
	case "initialize":
		version, _ := call.Params["protocolVersion"].(string)
		g.offered = append(g.offered, version)
		if g.refuseTop && version == protocolVersions[0] {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": call.ID,
				"error": map[string]any{"code": -32602, "message": "unsupported protocolVersion"},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0", "id": call.ID,
			"result": map[string]any{"protocolVersion": version},
		})
	case "notifications/initialized":
		_ = json.NewEncoder(w).Encode(map[string]any{})
	case "tools/list":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0", "id": call.ID,
			"result": g.toolResult,
		})
	}
}

func TestHandshakeFallsBackToTheOlderProtocolVersion(t *testing.T) {
	gateway := &versionAwareGateway{
		refuseTop: true,
		toolResult: map[string]any{
			"tools": []map[string]any{{"name": "read_document", "description": "reads one"}},
		},
	}
	server := httptest.NewServer(gateway)
	defer server.Close()

	client := New(server.URL, nil).WithTransport(server.Client().Transport)
	tools, err := client.ListToolsContext(context.Background())
	if err != nil {
		t.Fatalf("ListToolsContext: %v", err)
	}
	if len(gateway.offered) != 2 {
		t.Fatalf("offered versions = %v, want two attempts", gateway.offered)
	}
	if gateway.offered[0] != protocolVersions[0] || gateway.offered[1] != protocolVersions[1] {
		t.Fatalf("offered versions = %v, want newest first", gateway.offered)
	}
	if len(tools) != 1 || tools[0].Name != "read_document" {
		t.Fatalf("tools = %+v", tools)
	}
}

func TestHandshakeKeepsTheNewestProtocolVersionWhenItIsAccepted(t *testing.T) {
	gateway := &versionAwareGateway{
		toolResult: map[string]any{"tools": []map[string]any{{"name": "ping"}}},
	}
	server := httptest.NewServer(gateway)
	defer server.Close()

	client := New(server.URL, nil).WithTransport(server.Client().Transport)
	if _, err := client.ListToolsContext(context.Background()); err != nil {
		t.Fatalf("ListToolsContext: %v", err)
	}
	if len(gateway.offered) != 1 || gateway.offered[0] != protocolVersions[0] {
		t.Fatalf("offered versions = %v, want only the newest", gateway.offered)
	}
}
