package llm

// The minimal client over a fake chat-completion endpoint.

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"looplite/internal/credcrypt"
)

func testKey(fill byte) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{fill}, 32))
}

// fakeLLM answers one chat completion and records what it was asked.
func fakeLLM(t *testing.T, reply string) (*Client, *string) {
	t.Helper()
	var asked string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path = %s, want /chat/completions", r.URL.Path)
		}
		raw := make([]byte, 1<<16)
		n, _ := r.Body.Read(raw)
		asked = string(raw[:n])
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":` + quote(reply) + `}}]}`))
	}))
	t.Cleanup(server.Close)
	return &Client{
		baseURL: server.URL,
		model:   "test-model",
		apiKey:  "sk-test",
		http:    server.Client(),
	}, &asked
}

func quote(text string) string {
	var out strings.Builder
	out.WriteByte('"')
	for _, r := range text {
		switch r {
		case '"':
			out.WriteString(`\"`)
		case '\\':
			out.WriteString(`\\`)
		case '\n':
			out.WriteString(`\n`)
		default:
			out.WriteRune(r)
		}
	}
	out.WriteByte('"')
	return out.String()
}

func TestCompleteReadsTheChoice(t *testing.T) {
	client, asked := fakeLLM(t, "改好了")
	answer, err := client.Complete(context.Background(), "你是流程优化助手", "把提示词改温和些")
	if err != nil {
		t.Fatal(err)
	}
	if answer != "改好了" {
		t.Fatalf("answer = %q", answer)
	}
	if !strings.Contains(*asked, `"model":"test-model"`) || !strings.Contains(*asked, "把提示词改温和些") {
		t.Fatalf("request payload = %s", *asked)
	}
	if !hasAuthHeader(t, client) {
		t.Fatal("the client must send its api key as a bearer token")
	}
}

// hasAuthHeader checks the client actually sends the bearer token by making
// the endpoint demand it.
func hasAuthHeader(t *testing.T, client *Client) bool {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer server.Close()
	client.baseURL = server.URL
	answer, err := client.Complete(context.Background(), "s", "u")
	return err == nil && answer == "ok"
}

func TestUnconfiguredClientRefuses(t *testing.T) {
	client := &Client{}
	if _, err := client.Complete(context.Background(), "s", "u"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("error = %v, want ErrNotConfigured", err)
	}
	if client.Configured() {
		t.Fatal("an empty client must not report configured")
	}
}

func TestSealedAPIKeyOpensThroughTheKeyring(t *testing.T) {
	ring, err := credcrypt.Parse("test:" + testKey(7))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := ring.Seal([]byte("sk-secret"), "llm_api_key")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvBaseURL, "http://llm.invalid/v1")
	t.Setenv(EnvModel, "m")
	t.Setenv(EnvAPIKey, sealed)
	client, err := FromEnv(ring)
	if err != nil {
		t.Fatalf("FromEnv with a sealed key: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"unsealed"}}]}`))
	}))
	defer server.Close()
	client.baseURL = server.URL
	answer, err := client.Complete(context.Background(), "s", "u")
	if err != nil || answer != "unsealed" {
		t.Fatalf("answer = %q err = %v", answer, err)
	}
}

func TestBrokenServerSurfacesAsAnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer server.Close()
	client := &Client{baseURL: server.URL, model: "m", http: &http.Client{Timeout: 5 * time.Second}}
	if _, err := client.Complete(context.Background(), "s", "u"); err == nil {
		t.Fatal("a 500 must come back as an error")
	}
}
