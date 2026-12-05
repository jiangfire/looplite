package mcpclient

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNilClientHelpersAreSafe(t *testing.T) {
	var client *Client
	if client.Header("x") != "" {
		t.Fatal("the nil client returned a header value")
	}
	if client.Clone(time.Second) != nil {
		t.Fatal("the nil client was cloned")
	}
	if client.HeaderSnapshot() != nil {
		t.Fatal("the nil client returned a header snapshot")
	}
	client.SetHeaders(map[string]string{"X": "1"})
	client.WithTimeout(time.Second)
}

func TestHeaderLookupIgnoresCase(t *testing.T) {
	client := New("http://example.invalid/", map[string]string{"Authorization": "x"})
	if client.Header("authorization") != "x" {
		t.Fatal("the header lookup is case sensitive")
	}
	if client.Clone(time.Second).Header("Authorization") != "x" {
		t.Fatal("the clone lost the headers")
	}
	client.SetHeaders(map[string]string{"X-Test": "y"})
	if client.Header("x-test") != "y" {
		t.Fatal("SetHeaders did not replace the headers")
	}
	if client.Header("missing") != "" {
		t.Fatal("an absent header returned a value")
	}
	if copyHeaders(nil) != nil {
		t.Fatal("copying nil headers produced a map")
	}
}

func TestEventStreamReaderPicksTheEnvelopeAndSkipsNoise(t *testing.T) {
	stream := strings.NewReader("event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":0}\n\n" +
		"data: {\"jsonrpc\":\"2.0\",\"id\":2,\ndata: \"result\":{\"ok\":true}}\n\n")
	raw, err := readEventStream(stream)
	if err != nil {
		t.Fatalf("readEventStream: %v", err)
	}
	if !bytes.Contains(raw, []byte(`"ok":true`)) {
		t.Fatalf("the envelope was not read: %s", raw)
	}
}

func TestEventStreamReaderRejectsAnEmptyStream(t *testing.T) {
	if _, err := readEventStream(strings.NewReader("event: ping\n\n")); err == nil {
		t.Fatal("a stream without data was accepted")
	}
}

func TestEventStreamReaderReturnsATrailingEvent(t *testing.T) {
	raw, err := readEventStream(strings.NewReader(`data: {"jsonrpc":"2.0","id":1,"result":{}}`))
	if err != nil {
		t.Fatalf("readEventStream: %v", err)
	}
	if len(raw) == 0 {
		t.Fatal("the trailing event was dropped")
	}
}

func TestPayloadReaderFollowsTheContentType(t *testing.T) {
	resp := &http.Response{
		Header: http.Header{"Content-Type": {"application/json"}},
		Body:   io.NopCloser(strings.NewReader(`{"x":1}`)),
	}
	raw, err := readPayload(resp)
	if err != nil {
		t.Fatalf("readPayload: %v", err)
	}
	if string(raw) != `{"x":1}` {
		t.Fatalf("payload = %s", raw)
	}
}

func TestListToolsRejectsUnusableReplies(t *testing.T) {
	replies := []struct {
		status int
		body   string
	}{
		{http.StatusInternalServerError, "down"},
		{http.StatusOK, "bad"},
		{http.StatusOK, `{"jsonrpc":"2.0","id":1,"error":{"code":-1,"message":"no"}}`},
		{http.StatusOK, `{"jsonrpc":"2.0","id":1,"result":"bad"}`},
	}
	for _, reply := range replies {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(reply.status)
			_, _ = w.Write([]byte(reply.body))
		}))
		client := New(server.URL, nil).WithTransport(server.Client().Transport)
		client.mu.Lock()
		client.negotiated = true
		client.mu.Unlock()
		if _, err := client.ListToolsContext(nil); err == nil {
			t.Fatalf("the reply %d %q was accepted", reply.status, reply.body)
		}
		server.Close()
	}
}

func TestCallToolRejectsAGatewayComplaint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":"gateway failed"}`))
	}))
	defer server.Close()
	client := New(server.URL, nil).WithTransport(server.Client().Transport)
	client.mu.Lock()
	client.negotiated = true
	client.mu.Unlock()
	if _, err := client.CallToolContext(nil, "x", nil); err == nil {
		t.Fatal("a gateway complaint was accepted")
	}
}

func TestGatewayComplaintNeedsNeitherResultNorID(t *testing.T) {
	if _, ok := gatewayFault([]byte(`{"error":"boom"}`)); !ok {
		t.Fatal("a plain complaint was not recognised")
	}
	if _, ok := gatewayFault([]byte(`{"error":"boom","id":1}`)); ok {
		t.Fatal("a reply with an id was taken for a complaint")
	}
	if _, ok := gatewayFault([]byte(`{"error":"boom","result":{}}`)); ok {
		t.Fatal("a reply with a result was taken for a complaint")
	}
	if _, ok := gatewayFault([]byte(`{"result":{}}`)); ok {
		t.Fatal("a normal reply was taken for a complaint")
	}
}
