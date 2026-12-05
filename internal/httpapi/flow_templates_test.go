package httpapi

// The read-only flow template catalog over HTTP.

import (
	"net/http"
	"testing"
)

func TestFlowTemplatesListedOverHTTP(t *testing.T) {
	router, store := newTestRouter(t)
	seedFlow(t, store)
	human := humanClient(t, router, store, "lead")
	agent := agentClient(t, router, store, "bot")

	status, answer := human.do(http.MethodGet, "/api/flow-templates", nil)
	if status != http.StatusOK {
		t.Fatalf("GET /api/flow-templates: %d %s", status, answer)
	}
	templates, _ := answer["flowTemplates"].([]any)
	if len(templates) != 1 {
		t.Fatalf("catalog has %d templates, want 1", len(templates))
	}
	entry, _ := templates[0].(map[string]any)
	if entry["id"] != "test-flow" {
		t.Fatalf("template id = %v, want test-flow", entry["id"])
	}
	version, _ := entry["version"].(float64)
	if version != 1 {
		t.Fatalf("template version = %v, want 1", version)
	}
	nodes, _ := entry["nodes"].([]any)
	if len(nodes) != 2 {
		t.Fatalf("node summary has %d entries, want 2", len(nodes))
	}

	// The catalog asks for an identity, any identity: an agent token reads it
	// too, a stranger does not.
	status, _ = agent.do(http.MethodGet, "/api/flow-templates", nil)
	if status != http.StatusOK {
		t.Fatalf("agent GET /api/flow-templates: %d", status)
	}
	status, _ = apiClient{t: t, router: router}.do(http.MethodGet, "/api/flow-templates", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous GET /api/flow-templates: %d, want 401", status)
	}
}
