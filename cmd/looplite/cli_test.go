package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// testCLI builds a client against a fake platform and captures its output.
func testCLI(t *testing.T, handler http.Handler) (*cliClient, *bytes.Buffer) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	out := &bytes.Buffer{}
	return &cliClient{
		server: server.URL,
		http:   &http.Client{Timeout: 5 * time.Second},
		stdout: out, stderr: io.Discard,
	}, out
}

func TestLoginWithTokenStoresTheCredential(t *testing.T) {
	t.Setenv("LOOPLITE_CONFIG_DIR", t.TempDir())
	client, out := testCLI(t, http.NotFoundHandler())
	if err := client.login([]string{"--server", client.server, "--token", "llp_test_agent"}); err != nil {
		t.Fatal(err)
	}
	credentials, err := readCLICredentials()
	if err != nil {
		t.Fatal(err)
	}
	if credentials.Token != "llp_test_agent" || credentials.Server != client.server {
		t.Fatalf("credentials = %+v", credentials)
	}
	if !strings.Contains(out.String(), "logged in") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestLoginWithPasswordKeepsTheSessionCookie(t *testing.T) {
	t.Setenv("LOOPLITE_CONFIG_DIR", t.TempDir())
	platform := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/auth/password" {
			t.Fatalf("unexpected call %s %s", r.Method, r.URL.Path)
		}
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if body["login"] != "lead" || body["password"] != "pw" {
			http.Error(w, `{"error":"bad credentials"}`, http.StatusUnauthorized)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "looplite_session", Value: "session-value"})
		w.Write([]byte(`{"user":{"loginName":"lead"}}`))
	})
	client, _ := testCLI(t, platform)
	if err := client.login([]string{"--server", client.server, "--user", "lead", "--password", "pw"}); err != nil {
		t.Fatal(err)
	}
	credentials, err := readCLICredentials()
	if err != nil {
		t.Fatal(err)
	}
	if credentials.Cookie != "session-value" {
		t.Fatalf("credentials = %+v", credentials)
	}
}

func TestTasksListBuildsTheBoardQuery(t *testing.T) {
	var gotQuery string
	platform := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/work-orders" {
			t.Fatalf("unexpected call %s %s", r.Method, r.URL.Path)
		}
		gotQuery = r.URL.RawQuery
		w.Write([]byte(`{"orders":[],"total":0}`))
	})
	client, out := testCLI(t, platform)
	if err := client.tasks([]string{"list", "--status", "open", "--mine", "--mentions"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"status=open", "assignedToMe=1", "mentionsMe=1"} {
		if !strings.Contains(gotQuery, want) {
			t.Fatalf("query %q misses %q", gotQuery, want)
		}
	}
	if !strings.Contains(out.String(), `"total": 0`) {
		t.Fatalf("output = %q", out.String())
	}
}

func TestTasksClaimReadsTheVersionWhenTheFlagIsAbsent(t *testing.T) {
	var claimBody map[string]any
	platform := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/work-orders/wo-1":
			w.Write([]byte(`{"workOrder":{"id":"wo-1","version":7}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/work-orders/wo-1/claim":
			json.NewDecoder(r.Body).Decode(&claimBody)
			if r.Header.Get("Authorization") != "Bearer llp_test_agent" {
				t.Fatalf("claim went out without the token")
			}
			w.Write([]byte(`{"workOrder":{"id":"wo-1","status":"claimed"},"version":8}`))
		default:
			t.Fatalf("unexpected call %s %s", r.Method, r.URL.Path)
		}
	})
	client, _ := testCLI(t, platform)
	client.header = "Bearer llp_test_agent"
	if err := client.tasks([]string{"claim", "wo-1"}); err != nil {
		t.Fatal(err)
	}
	if claimBody["expectedVersion"] != float64(7) {
		t.Fatalf("claim body = %v, want the read version 7", claimBody)
	}
}

func TestTasksSubmitSendsTheSelfEvaluation(t *testing.T) {
	var submitBody map[string]any
	platform := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/work-orders/wo-1/submit" {
			t.Fatalf("unexpected call %s %s", r.Method, r.URL.Path)
		}
		json.NewDecoder(r.Body).Decode(&submitBody)
		w.Write([]byte(`{"workOrder":{"id":"wo-1","status":"in_review"},"version":9}`))
	})
	client, _ := testCLI(t, platform)
	err := client.tasks([]string{"submit", "wo-1", "--expect-version", "8",
		"--acceptance", "w1=pass:构建通过", "--acceptance", "a1=fail:缺列"})
	if err != nil {
		t.Fatal(err)
	}
	if submitBody["expectedVersion"] != float64(8) {
		t.Fatalf("submit body = %v", submitBody)
	}
	results := submitBody["acceptanceResults"].([]any)
	if len(results) != 2 {
		t.Fatalf("acceptance results = %v", results)
	}
	first := results[0].(map[string]any)
	if first["acceptanceId"] != "w1" || first["verdict"] != "pass" || first["note"] != "构建通过" {
		t.Fatalf("result[0] = %v", first)
	}
}

func TestParseAcceptanceFlagsRefusesBadInput(t *testing.T) {
	for _, bad := range []string{"noequals", "=pass", "w1=maybe"} {
		if _, err := parseAcceptanceFlags([]string{bad}); err == nil {
			t.Fatalf("%q was accepted", bad)
		}
	}
}

func TestResourcesGetPinsAVersion(t *testing.T) {
	platform := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/resources/cli_config/go-toolchain" || r.URL.Query().Get("version") != "1" {
			t.Fatalf("unexpected call %s", r.URL.String())
		}
		w.Write([]byte(`{"resources":[{"id":"go-toolchain","version":1}],"total":1}`))
	})
	client, out := testCLI(t, platform)
	if err := client.resources([]string{"get", "cli_config", "go-toolchain", "--version", "1"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "go-toolchain") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestAPIErrorsBecomeCLIErrors(t *testing.T) {
	platform := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"the order is held by \"other\""}`, http.StatusForbidden)
	})
	client, _ := testCLI(t, platform)
	err := client.tasks([]string{"show", "wo-1"})
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadCLIClientPrefersTheEnvironment(t *testing.T) {
	t.Setenv("LOOPLITE_CONFIG_DIR", t.TempDir())
	t.Setenv("LOOPLITE_API_URL", "http://platform.test")
	t.Setenv("LOOPLITE_API_TOKEN", "llp_env_token")
	if err := writeCLICredentials(cliCredentials{Server: "http://stored.test", Token: "llp_stored"}); err != nil {
		t.Fatal(err)
	}
	client, err := loadCLIClient()
	if err != nil {
		t.Fatal(err)
	}
	if client.server != "http://platform.test" || client.header != "Bearer llp_env_token" {
		t.Fatalf("client = %s %q", client.server, client.header)
	}
}
