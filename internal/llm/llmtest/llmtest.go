// Package llmtest is the fake chat-completion endpoint of the platform's
// tests: one httptest server that speaks the OpenAI-compatible wire format
// and answers by script.
//
// It exists so the self-optimization chain can run against a model without
// a network and without a credential. Two things make it more than a stub:
//
//   - It asserts the request the platform actually sent — the path, the
//     headers, and every field of the body the client generates — so a
//     client that drifts (another path, another field, a missing key) turns
//     the calling test red instead of quietly passing.
//   - It never replays a canned answer. A script is a table of rules that
//     match on the content of the request and derive the answer from it,
//     the way a model would: a request the rules do not expect gets no
//     answer at all, so a platform that sends the wrong request cannot
//     stumble into a green run by call order.
//
// The package is a test double: production code never imports it (the same
// arrangement as internal/repo/opentest.go). It lives next to internal/llm
// instead of inside it so the httptest dependency stays out of the package
// the shipped binary links, and instead of a _test.go file so tests in
// other packages can import it.
package llmtest

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"looplite/internal/llm"
)

// Request is one call the platform made, as the server saw it.
type Request struct {
	// Model is the model field of the body.
	Model string
	// System and User are the contents of the two messages, in order.
	System string
	User   string
	// Header is the header of the call.
	Header http.Header
	// Body is the decoded body, for assertions beyond the typed fields.
	Body map[string]any
	// Answer is what the server answered, filled in after the rule ran. It
	// is empty for a request that was refused.
	Answer string
}

// Rule is one line of the script: the first rule whose Match accepts the
// request answers it. Answer derives the reply from the request — the way
// a model derives it from the prompt — never from a constant the calling
// test also knows.
type Rule struct {
	// Name identifies the rule in failure messages.
	Name string
	// Match decides whether the rule speaks to this request.
	Match func(Request) bool
	// Answer derives the completion content from the request.
	Answer func(Request) string
}

// Server is the fake endpoint. It records every request and every
// assertion failure; a failed assertion also answers 500, so the calling
// client sees an error and the chain breaks loudly.
type Server struct {
	t      testing.TB
	model  string
	apiKey string
	rules  []Rule
	http   *httptest.Server

	mu       sync.Mutex
	requests []Request
	failures []string
}

// New starts the fake endpoint. model is the only model name it accepts;
// apiKey is the credential it demands, and an empty apiKey demands the
// absence of the Authorization header. The rules are the whole script.
func New(t testing.TB, model, apiKey string, rules ...Rule) *Server {
	t.Helper()
	if len(rules) == 0 {
		t.Fatalf("llmtest: a server without rules answers nothing")
	}
	server := &Server{t: t, model: model, apiKey: apiKey, rules: rules}
	server.http = httptest.NewServer(http.HandlerFunc(server.serve))
	t.Cleanup(server.http.Close)
	return server
}

// URL is the base URL of the endpoint, for LOOPLITE_LLM_BASE_URL.
func (s *Server) URL() string { return s.http.URL }

// Env points the process environment at this server, so llm.FromEnv builds
// a client that talks to it. The test still goes through the real client:
// payload, headers and response parsing are the production code path.
func (s *Server) Env(t *testing.T) {
	t.Helper()
	t.Setenv(llm.EnvBaseURL, s.URL())
	t.Setenv(llm.EnvModel, s.model)
	t.Setenv(llm.EnvAPIKey, s.apiKey)
}

// Requests returns the recorded requests, oldest first.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// Failures returns the assertion failures collected so far. Every entry
// already failed the test through t.Errorf; the list exists so a chain can
// assert at its end that nothing was flagged along the way.
func (s *Server) Failures() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.failures...)
}

// serve asserts the request, picks the rule that speaks to it and answers.
func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		s.refuse(w, fmt.Sprintf("read the body: %v", err))
		return
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		s.refuse(w, fmt.Sprintf("the body is not JSON: %v", err))
		return
	}
	request := Request{Header: r.Header.Clone(), Body: body}
	request.Model, _ = body["model"].(string)
	messages, _ := body["messages"].([]any)
	if len(messages) == 2 {
		first, _ := messages[0].(map[string]any)
		second, _ := messages[1].(map[string]any)
		request.System, _ = first["content"].(string)
		request.User, _ = second["content"].(string)
	}

	problems := s.assertRequest(r, body, messages)
	if len(problems) > 0 {
		for _, problem := range problems {
			s.flag(problem)
		}
		s.record(request)
		s.refuseQuietly(w)
		return
	}

	for _, rule := range s.rules {
		if !rule.Match(request) {
			continue
		}
		request.Answer = rule.Answer(request)
		s.record(request)
		writeJSON(w, http.StatusOK, map[string]any{
			"choices": []map[string]any{{
				"message": map[string]any{"role": "assistant", "content": request.Answer},
			}},
		})
		return
	}
	s.flag(fmt.Sprintf("no rule matched the request (system %.60q, user %.60q)",
		request.System, request.User))
	s.record(request)
	s.refuseQuietly(w)
}

// assertRequest checks everything the platform is supposed to send: the
// path, the headers, and every field the client generates in the body.
// Each problem comes back as one sentence.
func (s *Server) assertRequest(r *http.Request, body map[string]any, messages []any) []string {
	var problems []string
	if r.Method != http.MethodPost {
		problems = append(problems, fmt.Sprintf("the method is %s, want POST", r.Method))
	}
	if r.URL.Path != "/chat/completions" {
		problems = append(problems, fmt.Sprintf("the path is %q, want /chat/completions", r.URL.Path))
	}
	if got := r.Header.Get("Content-Type"); got != "application/json" {
		problems = append(problems, fmt.Sprintf("the Content-Type is %q, want application/json", got))
	}
	if s.apiKey != "" {
		if want := "Bearer " + s.apiKey; r.Header.Get("Authorization") != want {
			problems = append(problems, "the Authorization header is not the configured bearer key")
		}
	} else if got := r.Header.Get("Authorization"); got != "" {
		problems = append(problems, fmt.Sprintf("no key is configured but the request carries Authorization %q", got))
	}

	// The body holds exactly the fields the client generates: model,
	// messages, temperature. A field more or less means the client changed
	// shape and this double — and every chain that trusts it — must follow.
	for key := range body {
		switch key {
		case "model", "messages", "temperature":
		default:
			problems = append(problems, fmt.Sprintf("the body carries an unexpected field %q", key))
		}
	}
	for _, key := range []string{"model", "messages", "temperature"} {
		if _, found := body[key]; !found {
			problems = append(problems, fmt.Sprintf("the body misses the field %q", key))
		}
	}
	if model, _ := body["model"].(string); model != s.model {
		problems = append(problems, fmt.Sprintf("the body names the model %q, want %q", model, s.model))
	}
	if temperature, _ := body["temperature"].(float64); temperature != 0.2 {
		problems = append(problems, fmt.Sprintf("the temperature is %v, want 0.2", body["temperature"]))
	}
	if len(messages) != 2 {
		problems = append(problems, fmt.Sprintf("the body carries %d messages, want 2", len(messages)))
	} else {
		for i, want := range []string{"system", "user"} {
			message, _ := messages[i].(map[string]any)
			if role, _ := message["role"].(string); role != want {
				problems = append(problems, fmt.Sprintf("message %d has the role %v, want %q", i, message["role"], want))
			}
			if content, _ := message["content"].(string); content == "" {
				problems = append(problems, fmt.Sprintf("message %d has no content", i))
			}
			for key := range message {
				if key != "role" && key != "content" {
					problems = append(problems, fmt.Sprintf("message %d carries an unexpected field %q", i, key))
				}
			}
		}
	}
	return problems
}

// record appends the request to the ledger.
func (s *Server) record(request Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, request)
}

// flag notes one assertion failure and fails the test. It runs on the
// handler's goroutine, so it must never Fatalf.
func (s *Server) flag(problem string) {
	s.mu.Lock()
	s.failures = append(s.failures, problem)
	s.mu.Unlock()
	s.t.Errorf("llmtest: %s", problem)
}

// refuse answers a request that could not even be decoded.
func (s *Server) refuse(w http.ResponseWriter, problem string) {
	s.flag(problem)
	s.refuseQuietly(w)
}

// refuseQuietly answers 500: the client sees an error and the chain breaks.
func (s *Server) refuseQuietly(w http.ResponseWriter) {
	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"error": "llmtest: the request did not match the script",
	})
}

// writeJSON answers with one JSON document.
func writeJSON(w http.ResponseWriter, status int, document map[string]any) {
	raw, err := json.Marshal(document)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}
