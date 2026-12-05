package mcpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAcceptsEventStreamReadsTheAcceptHeader(t *testing.T) {
	cases := map[string]bool{
		"application/json":                                false,
		"text/event-stream":                               true,
		"application/json, text/event-stream":             true,
		"text/event-stream; q=0.5":                        true,
		"text/event-stream; q=0":                          false,
		"text/event-stream; q=1":                          true,
		"text/event-stream; q=2":                          false,
		"text/event-stream; q=not-a-number":               false,
		"application/json, text/event-stream; q=0.9":      true,
		"application/json;q=0.9, text/event-stream;q=0.1": true,
	}
	for header, want := range cases {
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		req.Header.Set("Accept", header)
		if got := AcceptsEventStream(req); got != want {
			t.Fatalf("Accept %q = %v, want %v", header, got, want)
		}
	}
	if AcceptsEventStream(nil) {
		t.Fatal("a missing request accepted the event stream")
	}
}

func TestWriteToolResponseAnswersWithTheToolResult(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	rec := httptest.NewRecorder()
	WriteToolResponse(rec, req, 7, func() (json.RawMessage, error) {
		return json.RawMessage(`{"ok":true}`), nil
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}
	if !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestWriteToolResponseReportsAFailedCall(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	rec := httptest.NewRecorder()
	WriteToolResponse(rec, req, 7, func() (json.RawMessage, error) {
		return nil, errors.New("the tool failed")
	})
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadGateway)
	}
	if !strings.Contains(rec.Body.String(), "gateway unavailable") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestWriteToolResponseAcceptsAnEmptyResult(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	rec := httptest.NewRecorder()
	WriteToolResponse(rec, req, 7, func() (json.RawMessage, error) {
		return nil, nil
	})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusAccepted)
	}
}
