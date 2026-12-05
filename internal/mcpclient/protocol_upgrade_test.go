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
	case "tools/call":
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
			"content":           []map[string]any{{"type": "text", "text": "body text"}},
			"structuredContent": map[string]any{"document_id": "d-1", "title": "structured title"},
		},
	}
	server := httptest.NewServer(gateway)
	defer server.Close()

	client := New(server.URL, nil).WithTransport(server.Client().Transport)
	text, structured, err := client.CallToolStructuredContext(context.Background(), "get_content", map[string]any{"file_id": "d-1"})
	if err != nil {
		t.Fatalf("CallToolStructuredContext: %v", err)
	}
	if len(gateway.offered) != 2 {
		t.Fatalf("offered versions = %v, want two attempts", gateway.offered)
	}
	if gateway.offered[0] != protocolVersions[0] || gateway.offered[1] != protocolVersions[1] {
		t.Fatalf("offered versions = %v, want newest first", gateway.offered)
	}
	if text != "body text" {
		t.Fatalf("text = %q", text)
	}
	var decoded map[string]any
	if err := json.Unmarshal(structured, &decoded); err != nil {
		t.Fatalf("structured content is not an object: %v", err)
	}
	if decoded["document_id"] != "d-1" {
		t.Fatalf("structured content = %v", decoded)
	}
}

func TestHandshakeKeepsTheNewestProtocolVersionWhenItIsAccepted(t *testing.T) {
	gateway := &versionAwareGateway{
		toolResult: map[string]any{"content": []map[string]any{{"type": "text", "text": "ok"}}},
	}
	server := httptest.NewServer(gateway)
	defer server.Close()

	client := New(server.URL, nil).WithTransport(server.Client().Transport)
	if _, err := client.CallTool("ping_tool", nil); err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if len(gateway.offered) != 1 || gateway.offered[0] != protocolVersions[0] {
		t.Fatalf("offered versions = %v, want only the newest", gateway.offered)
	}
}
