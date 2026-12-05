package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"looplite/internal/application"
)

func TestHTTPHandlerCoversTheMethodAndParseBranches(t *testing.T) {
	handler := New(LocalInvoker{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusNotFound)
	})}).HTTPHandler()
	for _, branch := range []struct {
		method string
		body   string
		status int
	}{
		{http.MethodGet, "", http.StatusMethodNotAllowed},
		{http.MethodDelete, "", http.StatusNoContent},
		{http.MethodPut, "", http.StatusMethodNotAllowed},
		{http.MethodPost, "bad", http.StatusBadRequest},
		{http.MethodPost, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, http.StatusAccepted},
	} {
		req := httptest.NewRequest(branch.method, "/", strings.NewReader(branch.body))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != branch.status {
			t.Fatalf("%s: %d, want %d", branch.method, rec.Code, branch.status)
		}
	}
}

func TestDispatchAnswersEveryProtocolMethod(t *testing.T) {
	server := New(LocalInvoker{Handler: http.NotFoundHandler()})
	for _, method := range []string{"ping", "resources/list", "resources/templates/list", "no/such/method"} {
		response := server.dispatch(context.Background(), rpcRequest{JSONRPC: "2.0", ID: 1, Method: method})
		if response == nil {
			t.Fatalf("%s returned no answer", method)
		}
	}
	if response := server.dispatch(context.Background(), rpcRequest{Method: "notifications/initialized"}); response != nil {
		t.Fatalf("a notification produced an answer: %+v", response)
	}
}

func TestNegotiatedProtocolFallsBackToTheNewestRevision(t *testing.T) {
	cases := map[string]string{
		"2024-11-05": "2024-11-05",
		"2025-03-26": "2025-03-26",
		"2025-06-18": "2025-06-18",
		"old":        "2025-06-18",
		"":           "2025-06-18",
	}
	for offered, want := range cases {
		request := rpcRequest{Params: json.RawMessage(`{"protocolVersion":"` + offered + `"}`)}
		if got := negotiatedProtocol(request); got != want {
			t.Fatalf("protocol %q = %s, want %s", offered, got, want)
		}
	}
}

func TestValidateValueCoversThePrimitiveAndCompositionBranches(t *testing.T) {
	cases := []struct {
		schema map[string]any
		value  any
		ok     bool
	}{
		{map[string]any{"type": "string"}, "x", true},
		{map[string]any{"type": "string"}, 1, false},
		{map[string]any{"type": "integer"}, json.Number("2"), true},
		{map[string]any{"type": "integer"}, float64(2.5), false},
		{map[string]any{"type": "number"}, json.Number("bad"), false},
		{map[string]any{"type": "boolean"}, true, true},
		{map[string]any{"type": "boolean"}, "true", false},
		{map[string]any{"type": "array", "items": map[string]any{"type": "string"}}, []any{"x"}, true},
		{map[string]any{"type": "array"}, "x", false},
		{map[string]any{"type": "string", "enum": []any{"a", "b"}}, "c", false},
		{map[string]any{"oneOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "number"}}}, "x", true},
		{map[string]any{"allOf": []any{map[string]any{"type": "string"}, map[string]any{"enum": []any{"x"}}}}, "x", true},
		{map[string]any{"properties": map[string]any{"x": map[string]any{"type": "string"}}, "required": []any{"x"}, "additionalProperties": false}, map[string]any{"y": "x"}, false},
	}
	for index, branch := range cases {
		err := validateValue(branch.schema, branch.value, "value")
		if (err == nil) != branch.ok {
			t.Fatalf("%d: err=%v", index, err)
		}
	}
}

func TestStdioReportsTheFailuresOfEveryCallKind(t *testing.T) {
	server := New(LocalInvoker{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "failed", http.StatusInternalServerError)
	})})
	input := strings.Join([]string{
		"bad",
		`{"jsonrpc":"2.0","id":1,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":2,"method":"resources/read","params":{"uri":"bad://x"}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"missing","arguments":{}}}`,
	}, "\n")
	var out bytes.Buffer
	if err := server.ServeStdio(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"parse error", "resource read failed", "invalid tool call"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("output missing %q: %s", want, out.String())
		}
	}
	if len(resourceTemplates()) != 2 || toolError("x", 400)["isError"] != true {
		t.Fatal("resource/tool helpers")
	}
	if toolContent(InvokeResult{Status: http.StatusNoContent})["isError"] != false {
		t.Fatal("empty successful result")
	}
}

func TestResourceReadCoversTheSupportedAndRejectedURIs(t *testing.T) {
	server := testServer(LocalInvoker{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "bad") {
			http.Error(w, "no", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = w.Write([]byte("content"))
	})},
		application.Operation{Name: "runs_logs_download", Method: "GET", Path: "/api/runs/{id}/logs.txt"},
		application.Operation{Name: "runs_artifact_get", Method: "GET", Path: "/api/runs/{id}/artifacts/{artifactId}"},
	)
	for _, uri := range []string{
		"looplite://runs/run-1/logs",
		"looplite://runs/run-1/artifacts/art-1",
	} {
		raw := []byte(`{"uri":"` + uri + `"}`)
		result, err := server.readResource(context.Background(), raw)
		if err != nil || result["contents"] == nil {
			t.Fatalf("%s = %#v, %v", uri, result, err)
		}
	}
	for _, raw := range [][]byte{
		[]byte(`{`),
		[]byte(`{"uri":"looplite://runs/run-1/unknown"}`),
		[]byte(`{"uri":"looplite://runs/bad/logs"}`),
	} {
		if _, err := server.readResource(context.Background(), raw); err == nil {
			t.Fatalf("resource accepted: %s", raw)
		}
	}
}

func TestResourceReadOfAnUnpublishedOperationIsRefused(t *testing.T) {
	// The catalog is empty during A0, so the operation behind the resource
	// does not exist. The read has to fail with a clear error instead of
	// reaching the API with an empty path.
	server := New(LocalInvoker{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("an unpublished resource reached the API: %s %s", r.Method, r.URL.String())
	})})
	raw := []byte(`{"uri":"looplite://runs/run-1/logs"}`)
	if _, err := server.readResource(context.Background(), raw); err == nil {
		t.Fatal("an unpublished resource was served")
	}
}

func TestToolCallRejectsMalformedArguments(t *testing.T) {
	server := testServer(LocalInvoker{Handler: http.NotFoundHandler()},
		application.Operation{Name: "projects_list", Method: "GET", Path: "/api/projects", ReadOnly: true},
	)
	if _, err := server.callTool(context.Background(), []byte(`{`)); err == nil {
		t.Fatal("invalid tool params accepted")
	}
	result, err := server.callTool(context.Background(), []byte(`{"name":"projects_list","arguments":[]}`))
	if err != nil || result["isError"] != true {
		t.Fatalf("array arguments = %#v, %v", result, err)
	}
}
