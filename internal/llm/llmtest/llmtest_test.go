package llmtest

// The double is only worth anything if its assertions bite. These tests
// drive it with wrong requests — through the real client and past it — and
// prove each kind of drift turns into a refusal. The refusal paths flag
// through t.Errorf by design; the tests that exercise them on purpose run
// the server on a quietTB so the expected flags do not fail the test.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"looplite/internal/llm"
)

// quietTB swallows the Errorf of the server so a test can exercise a
// refusal on purpose. Everything else delegates to the real test handle.
type quietTB struct {
	testing.TB
}

func (quietTB) Errorf(string, ...any) {}

// echoRules is a script of two rules that answer by the content of the
// request, the way the A3 scripts do: the reply is derived from the prompt,
// never a constant the test also knows.
func echoRules() []Rule {
	return []Rule{
		{
			Name:  "gentle",
			Match: func(r Request) bool { return strings.Contains(r.User, "温和") },
			Answer: func(r Request) string {
				return "gentle:" + r.User[strings.LastIndex(r.User, ":")+1:]
			},
		},
		{
			Name:  "heavy",
			Match: func(r Request) bool { return strings.Contains(r.User, "压测") },
			Answer: func(r Request) string {
				return "heavy:" + r.User[strings.LastIndex(r.User, ":")+1:]
			},
		},
	}
}

// TestTheServerAnswersByTheRequestContent runs the real client against the
// double: the answer follows the request, and nothing was flagged. This
// test uses the real test handle: any flag fails it.
func TestTheServerAnswersByTheRequestContent(t *testing.T) {
	server := New(t, "fake-model", "fake-key", echoRules()...)
	server.Env(t)
	client, err := llm.FromEnv(nil)
	if err != nil {
		t.Fatal(err)
	}
	answer, _, err := client.Complete(context.Background(), "sys", "Instruction: 改温和些:alpha")
	if err != nil {
		t.Fatal(err)
	}
	if answer != "gentle:alpha" {
		t.Fatalf("answer = %q, want the gentle rule's derivation", answer)
	}
	answer, _, err = client.Complete(context.Background(), "sys", "Instruction: 加压测:beta")
	if err != nil {
		t.Fatal(err)
	}
	if answer != "heavy:beta" {
		t.Fatalf("answer = %q, want the heavy rule's derivation", answer)
	}
	if failures := server.Failures(); len(failures) != 0 {
		t.Fatalf("the server flagged %v", failures)
	}
	requests := server.Requests()
	if len(requests) != 2 {
		t.Fatalf("the server saw %d requests, want 2", len(requests))
	}
	if requests[0].Model != "fake-model" || requests[0].System != "sys" {
		t.Fatalf("the recorded request = %+v", requests[0])
	}
	if requests[0].Answer != "gentle:alpha" {
		t.Fatalf("the recorded answer = %q", requests[0].Answer)
	}
}

// TestTheServerRefusesTheWrongModel: the client sends a model name the
// server does not expect — the call must fail, not pass by call order.
func TestTheServerRefusesTheWrongModel(t *testing.T) {
	server := New(quietTB{t}, "fake-model", "", echoRules()...)
	t.Setenv(llm.EnvBaseURL, server.URL())
	t.Setenv(llm.EnvModel, "another-model")
	t.Setenv(llm.EnvAPIKey, "")
	client, err := llm.FromEnv(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := client.Complete(context.Background(), "sys", "改温和些:alpha"); err == nil {
		t.Fatal("a wrong model name must not get an answer")
	}
	assertFlagged(t, server, "names the model")
}

// TestTheServerRefusesTheWrongPath drives past the client: a call to any
// other path is refused.
func TestTheServerRefusesTheWrongPath(t *testing.T) {
	server := New(quietTB{t}, "fake-model", "", echoRules()...)
	status := post(t, server.URL()+"/v1/completions", "", validBody("fake-model"))
	if status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", status)
	}
	assertFlagged(t, server, "the path is")
}

// TestTheServerRefusesAWrongKey: a configured key must arrive, exactly.
func TestTheServerRefusesAWrongKey(t *testing.T) {
	server := New(quietTB{t}, "fake-model", "fake-key", echoRules()...)
	status := post(t, server.URL()+"/chat/completions", "", validBody("fake-model"))
	if status != http.StatusInternalServerError {
		t.Fatalf("no key: status = %d, want 500", status)
	}
	status = post(t, server.URL()+"/chat/completions", "Bearer wrong", validBody("fake-model"))
	if status != http.StatusInternalServerError {
		t.Fatalf("wrong key: status = %d, want 500", status)
	}
	status = post(t, server.URL()+"/chat/completions", "Bearer fake-key", validBody("fake-model"))
	if status != http.StatusOK {
		t.Fatalf("right key: status = %d, want 200", status)
	}
	if failures := server.Failures(); len(failures) != 2 {
		t.Fatalf("the server flagged %v, want the two refusals", failures)
	}
}

// TestTheServerRefusesAKeyNobodyConfigured: without a configured key the
// Authorization header must be absent.
func TestTheServerRefusesAKeyNobodyConfigured(t *testing.T) {
	server := New(quietTB{t}, "fake-model", "", echoRules()...)
	status := post(t, server.URL()+"/chat/completions", "Bearer stray", validBody("fake-model"))
	if status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", status)
	}
	assertFlagged(t, server, "Authorization")
}

// TestTheServerRefusesAnExtraField: the client generating one field more
// than the double knows is drift, and drift is red.
func TestTheServerRefusesAnExtraField(t *testing.T) {
	server := New(quietTB{t}, "fake-model", "", echoRules()...)
	body := validBody("fake-model")
	body["stream"] = true
	status := post(t, server.URL()+"/chat/completions", "", body)
	if status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", status)
	}
	assertFlagged(t, server, "unexpected field")
}

// TestTheServerRefusesAMissingField: a body without the temperature field
// is drift too.
func TestTheServerRefusesAMissingField(t *testing.T) {
	server := New(quietTB{t}, "fake-model", "", echoRules()...)
	body := validBody("fake-model")
	delete(body, "temperature")
	status := post(t, server.URL()+"/chat/completions", "", body)
	if status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", status)
	}
	assertFlagged(t, server, "misses the field")
}

// TestTheServerRefusesARequestNoRuleMatches: an unexpected request gets no
// answer, so a platform that asks the wrong thing cannot pass by order.
func TestTheServerRefusesARequestNoRuleMatches(t *testing.T) {
	server := New(quietTB{t}, "fake-model", "", echoRules()...)
	body := validBody("fake-model")
	body["messages"] = []map[string]any{
		{"role": "system", "content": "sys"},
		{"role": "user", "content": "something nobody scripted"},
	}
	status := post(t, server.URL()+"/chat/completions", "", body)
	if status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", status)
	}
	assertFlagged(t, server, "no rule matched")
}

// TestTheEnvHelperPointsTheClientAtTheServer: Env wires the three variables
// of the client, and the client then reports itself configured.
func TestTheEnvHelperPointsTheClientAtTheServer(t *testing.T) {
	server := New(t, "fake-model", "fake-key", echoRules()...)
	server.Env(t)
	client, err := llm.FromEnv(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !client.Configured() {
		t.Fatal("the client is not configured")
	}
	if client.BaseURL() != server.URL() || client.Model() != "fake-model" {
		t.Fatalf("client = %s %s", client.BaseURL(), client.Model())
	}
}

// validBody is the body the platform sends, as the double expects it.
func validBody(model string) map[string]any {
	return map[string]any{
		"model": model,
		"messages": []map[string]any{
			{"role": "system", "content": "sys"},
			{"role": "user", "content": "Instruction: 改温和些:alpha"},
		},
		"temperature": 0.2,
	}
}

// post sends one raw call and returns the status.
func post(t *testing.T, url, authorization string, body map[string]any) int {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	return response.StatusCode
}

// assertFlagged proves the server flagged at least one failure containing
// the fragment.
func assertFlagged(t *testing.T, server *Server, fragment string) {
	t.Helper()
	for _, failure := range server.Failures() {
		if strings.Contains(failure, fragment) {
			return
		}
	}
	t.Errorf("no failure mentions %q: %v", fragment, server.Failures())
}
