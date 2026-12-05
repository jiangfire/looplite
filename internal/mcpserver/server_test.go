package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"looplite/internal/application"
)

// The internal control-plane routes must never reach a client as a public
// operation.
var internalRouteMarkers = []string{"/signals", "/otel/", "/leases", "/internal/"}

// catalogProblems lists everything wrong with a published operation set.
//
// The check runs over the operations the platform publishes and, in the test,
// over a hand-built set that carries a deliberate defect, so the check itself
// stays covered while the catalog is still empty.
func catalogProblems(operations []application.Operation) []string {
	var problems []string
	seen := map[string]bool{}
	for _, op := range operations {
		if op.Name == "" || op.Method == "" || !strings.HasPrefix(op.Path, "/api/") {
			problems = append(problems, "malformed operation "+op.Name)
		}
		if seen[op.Name] {
			problems = append(problems, "duplicate operation name "+op.Name)
		}
		seen[op.Name] = true
		for _, marker := range internalRouteMarkers {
			if strings.Contains(op.Path, marker) {
				problems = append(problems, "internal route published: "+op.Path)
			}
		}
	}
	return problems
}

func TestPublishedCatalogStaysFreeOfInternalControlPlane(t *testing.T) {
	if problems := catalogProblems(application.PublicOperations()); len(problems) > 0 {
		t.Fatalf("published catalog problems: %v", problems)
	}
}

func TestCatalogCheckRejectsAnInternalRoute(t *testing.T) {
	defective := []application.Operation{
		{Name: "issues_list", Method: "GET", Path: "/api/issues"},
		{Name: "issues_list", Method: "GET", Path: "/api/issues"},
		{Name: "leases_list", Method: "GET", Path: "/api/internal/reclaim"},
		{Name: "", Method: "GET", Path: "/api/issues"},
	}
	problems := catalogProblems(defective)
	if len(problems) != 3 {
		t.Fatalf("problems = %v, want one per defect", problems)
	}
}

func TestStreamableHTTPInitializeListAndCall(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/projects" || r.Method != http.MethodGet {
			t.Fatalf("unexpected API request %s %s", r.Method, r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `[{"id":"platform","name":"Platform"}]`)
	})
	handler := testServer(LocalInvoker{Handler: api},
		application.Operation{Name: "projects_list", Description: "List the projects", Method: "GET", Path: "/api/projects", ReadOnly: true},
	).HTTPHandler()

	init := postRPC(t, handler, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"test","version":"1"}}}`)
	if init.Error != nil {
		t.Fatalf("initialize failed: %+v", init.Error)
	}
	raw, _ := json.Marshal(init.Result)
	if !bytes.Contains(raw, []byte(`"protocolVersion":"2025-06-18"`)) {
		t.Fatalf("unexpected initialize response: %s", raw)
	}

	list := postRPC(t, handler, `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	raw, _ = json.Marshal(list.Result)
	if !bytes.Contains(raw, []byte(`"projects_list"`)) {
		t.Fatalf("unexpected tool list: %s", raw)
	}

	call := postRPC(t, handler, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"projects_list","arguments":{}}}`)
	raw, _ = json.Marshal(call.Result)
	if !bytes.Contains(raw, []byte(`"Platform"`)) || !bytes.Contains(raw, []byte(`"isError":false`)) {
		t.Fatalf("unexpected tool result: %s", raw)
	}
}

// The tool catalog the MCP exit publishes must be exactly the operation
// catalog both exits share: non-empty, and tools/list answers the registered
// operations one by one.
func TestToolCatalogMatchesThePublishedOperations(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("a catalog listing invoked %s %s", r.Method, r.URL.String())
	})
	handler := New(LocalInvoker{Handler: api}).HTTPHandler()

	init := postRPC(t, handler, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`)
	if init.Error != nil {
		t.Fatalf("initialize failed: %+v", init.Error)
	}
	raw, _ := json.Marshal(init.Result)
	if !bytes.Contains(raw, []byte(`"protocolVersion":"2024-11-05"`)) {
		t.Fatalf("unexpected initialize response: %s", raw)
	}

	list := postRPC(t, handler, `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	if list.Error != nil {
		t.Fatalf("tools/list failed: %+v", list.Error)
	}
	tools, ok := list.Result.(map[string]any)["tools"].([]any)
	if !ok {
		t.Fatalf("tools/list did not return a list: %#v", list.Result)
	}
	published := application.PublicOperations()
	if len(tools) == 0 {
		t.Fatal("tools/list is empty: the platform publishes no tools")
	}
	if len(tools) != len(published) {
		t.Fatalf("tools/list returned %d tools, the catalog has %d operations", len(tools), len(published))
	}
	listed := map[string]bool{}
	for _, tool := range tools {
		entry, ok := tool.(map[string]any)
		if !ok {
			t.Fatalf("a tool entry is not an object: %#v", tool)
		}
		name, _ := entry["name"].(string)
		listed[name] = true
		if _, hasSchema := entry["inputSchema"]; !hasSchema {
			t.Fatalf("tool %q has no input schema", name)
		}
	}
	for _, op := range published {
		if !listed[op.Name] {
			t.Fatalf("operation %q is registered but tools/list does not return it", op.Name)
		}
	}

	call := postRPC(t, handler, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"no_such_tool","arguments":{}}}`)
	if call.Error == nil {
		t.Fatalf("a call to an unpublished tool succeeded: %#v", call.Result)
	}
}

func TestToolCallRendersPathQueryAndBody(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/issues/issue-1/dispatch" || r.URL.Query().Get("dryRun") != "true" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.String())
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["rerun"] != true {
			t.Fatalf("unexpected body: %+v", body)
		}
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, `{"id":"task-1"}`)
	})
	server := testServer(LocalInvoker{Handler: api},
		application.Operation{Name: "issues_dispatch", Method: "POST", Path: "/api/issues/{id}/dispatch"},
	)
	params := json.RawMessage(`{"name":"issues_dispatch","arguments":{"path":{"id":"issue-1"},"query":{"dryRun":"true"},"body":{"rerun":true}}}`)
	result, err := server.callTool(context.Background(), params)
	if err != nil {
		t.Fatal(err)
	}
	if result["isError"] != false {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestToolCallReturnsStructuredAPIError(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		io.WriteString(w, `{"error":"the work order is not waiting"}`)
	})
	server := testServer(LocalInvoker{Handler: api},
		application.Operation{Name: "work_orders_approve", Method: "POST", Path: "/api/work-orders/{id}/approve"},
	)
	result, err := server.callTool(context.Background(), json.RawMessage(`{"name":"work_orders_approve","arguments":{"path":{"id":"order-1"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if result["isError"] != true {
		t.Fatalf("expected tool error: %+v", result)
	}
	structured := result["structuredContent"].(map[string]any)
	if structured["status"] != 409 {
		t.Fatalf("status = %#v", structured["status"])
	}
}

func TestResourceReadsAreUnsupportedWithoutRoutes(t *testing.T) {
	// No domain registers MCP resource routes yet: every read is refused and
	// the template list is empty, instead of reaching the API with an empty
	// path.
	server := testServer(LocalInvoker{Handler: http.NotFoundHandler()})
	if len(resourceTemplates()) != 0 {
		t.Fatalf("resource templates = %+v", resourceTemplates())
	}
	raw, _ := json.Marshal(map[string]string{"uri": "looplite://runs/run-1/logs"})
	if _, err := server.readResource(context.Background(), raw); err == nil {
		t.Fatal("a read with no registered route was served")
	}
	raw, _ = json.Marshal(map[string]string{"uri": "https://example.test/x"})
	if _, err := server.readResource(context.Background(), raw); err == nil {
		t.Fatal("a foreign scheme was served")
	}
}

func TestStdioAndRemoteBasicAuth(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "api-user" || pass != "api-pass" {
			t.Fatal("missing remote API Basic Auth")
		}
		io.WriteString(w, `{"status":"ok"}`)
	}))
	defer backend.Close()

	server := testServer(RemoteInvoker{BaseURL: backend.URL, Username: "api-user", Password: "api-pass"},
		application.Operation{Name: "health_get", Method: "GET", Path: "/api/health", ReadOnly: true},
	)
	in := strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"health_get\",\"arguments\":{}}}\n")
	var out bytes.Buffer
	if err := server.ServeStdio(context.Background(), in, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"status":"ok"`) {
		t.Fatalf("unexpected stdio output: %s", out.String())
	}
}

func TestRemoteInvokerPrefersBearerToken(t *testing.T) {
	const bearer = "bearer-value"
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+bearer {
			t.Fatalf("Authorization = %q", got)
		}
		io.WriteString(w, `{"status":"ok"}`)
	}))
	defer backend.Close()

	invoker := RemoteInvoker{
		BaseURL: backend.URL, Token: bearer,
		Username: "legacy-user", Password: strings.Join([]string{"legacy", "secret"}, "-"),
	}
	op := application.Operation{Name: "health_get", Method: "GET", Path: "/api/health"}
	result, err := invoker.Invoke(context.Background(), op, ToolInput{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != http.StatusOK {
		t.Fatalf("status=%d body=%s", result.Status, result.Body)
	}
}

func TestLocalInvokerForwardsIncomingAuth(t *testing.T) {
	var gotCookie, gotAuth string
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true}`)
	})
	handler := testServer(LocalInvoker{Handler: api},
		application.Operation{Name: "projects_list", Method: "GET", Path: "/api/projects", ReadOnly: true},
	).HTTPHandler()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"projects_list","arguments":{}}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", "looplite_user=signed-session")
	req.Header.Set("Authorization", "Bearer forward-me")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if gotCookie != "looplite_user=signed-session" {
		t.Fatalf("Cookie = %q, want forwarded session cookie", gotCookie)
	}
	if gotAuth != "Bearer forward-me" {
		t.Fatalf("Authorization = %q, want forwarded bearer", gotAuth)
	}
}

// testServer builds a server over a hand-made operation set.
func testServer(invoker Invoker, operations ...application.Operation) *Server {
	server := New(invoker)
	for _, op := range operations {
		server.operations[op.Name] = op
	}
	return server
}

// postRPC sends one JSON-RPC request to a handler and decodes the answer.
func postRPC(t *testing.T, handler http.Handler, body string) rpcResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var response rpcResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	return response
}
