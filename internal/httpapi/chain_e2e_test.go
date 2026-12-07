package httpapi

// The business chain of the platform, run against a real database.
//
// The unit tests of this package run on an in-memory store: they prove that
// the handlers do what they claim, but not that the datastore behind them
// holds the state. This test closes that gap. It opens the database the
// environment names, drives the whole chain over real HTTP — a human signs
// in, mints a token for the agent and opens a work order; the agent claims
// it, starts it, registers an output and files its self-evaluation; a human
// approves at the manual gate — and then checks the state that is left
// behind.
//
// The test is skipped unless LOOPLITE_E2E_DSN names a database: it never
// invents one. The continuous integration runs it on SQLite and on MySQL,
// which is the point of it: the same chain must leave the same state behind
// on both databases. The summary of the run is written to
// LOOPLITE_E2E_SUMMARY, and the two runs are compared.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"looplite/internal/credcrypt"
	"looplite/internal/domain"
	"looplite/internal/repo"
)

const (
	// envE2EDSN names the database the chain runs on. Without it the chain
	// is skipped: a test never invents a datastore.
	envE2EDSN = "LOOPLITE_E2E_DSN"
	// envE2ESummary is the file the summary of the run is written to. The
	// continuous integration compares the summary of the SQLite run with the
	// summary of the MySQL run.
	envE2ESummary = "LOOPLITE_E2E_SUMMARY"

	// chainLogin and chainPassword are the test account of the chain. They
	// are test values of a throwaway database, not credentials of anything.
	chainLogin    = "chain-human"
	chainPassword = "chain-password"
	// chainAcceptanceID is the id of the one acceptance condition the chain
	// judges.
	chainAcceptanceID = "chain-acceptance-1"
)

// TestTheBusinessChainOnARealDatabase drives the whole chain over HTTP on the
// database the environment names.
func TestTheBusinessChainOnARealDatabase(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv(envE2EDSN))
	if dsn == "" {
		t.Skipf("%s is not set: the chain runs against a real database only", envE2EDSN)
	}
	store := openChainStore(t, dsn)
	createAccount(t, store, chainLogin, chainPassword)
	// The binary chain of the same job (ci/chain.sh) rides on this database
	// and mints its work order in the project "chain-binary" and its issue
	// chain in "chain-issue": the projects, like the account, are
	// prerequisites the Go test puts in place.
	for _, project := range []domain.Project{
		{ID: "chain", Name: "the chain"},
		{ID: "chain-binary", Name: "the chain of the shipped binary"},
		{ID: "chain-issue", Name: "the issue chain of the shipped binary"},
	} {
		if err := store.PutProject(project); err != nil {
			t.Fatal(err)
		}
	}

	server := httptestServer(t, store)
	browser := newBrowserClient(t)
	agent := &http.Client{}

	// The human signs in.
	status, answer := chainRequest(t, browser, http.MethodPost, server+"/api/auth/password",
		map[string]string{"Origin": server},
		map[string]any{"login": chainLogin, "password": chainPassword})
	chainExpect(t, status, answer, http.StatusOK, "the human signs in")

	// The human mints the token of the agent. A token is the agent side: it
	// may claim and write back, it may not judge at the manual gate.
	status, answer = chainRequest(t, browser, http.MethodPost, server+"/api/auth/tokens", nil,
		map[string]any{"name": "chain"})
	chainExpect(t, status, answer, http.StatusCreated, "the human mints a token")
	token, _ := answer["plaintext"].(string)
	if token == "" {
		t.Fatal("the minted token is empty")
	}
	bearer := map[string]string{"Authorization": "Bearer " + token}

	// The human opens the work order.
	status, answer = chainRequest(t, browser, http.MethodPost, server+"/api/work-orders", nil,
		map[string]any{
			"projectId":   "chain",
			"title":       "the chain of the platform",
			"requirement": "run the chain from the open work order to the finished one",
			"acceptance": []map[string]any{{
				"id": chainAcceptanceID, "title": "the chain ends in a finished work order",
				"detail": "the work order is approved at the manual gate", "required": true,
			}},
		})
	chainExpect(t, status, answer, http.StatusCreated, "the human opens a work order")
	id, version := chainOrder(t, answer)

	// The agent claims the work order. The claim locks the baseline.
	status, answer = chainRequest(t, agent, http.MethodPost, server+"/api/work-orders/"+id+"/claim",
		bearer, map[string]any{"expectedVersion": version})
	chainExpect(t, status, answer, http.StatusOK, "the agent claims the work order")
	_, version = chainOrder(t, answer)

	// The agent starts the work.
	status, answer = chainRequest(t, agent, http.MethodPatch, server+"/api/work-orders/"+id,
		bearer, map[string]any{"expectedVersion": version, "action": "start", "body": "the work begins"})
	chainExpect(t, status, answer, http.StatusOK, "the agent starts the work")
	_, version = chainOrder(t, answer)

	// The agent registers what it delivers.
	status, answer = chainRequest(t, agent, http.MethodPatch, server+"/api/work-orders/"+id,
		bearer, map[string]any{
			"expectedVersion": version, "action": "output",
			"outputs": []map[string]any{{
				"kind": "doc", "title": "the report of the chain",
				"url": "https://example.invalid/chain-report",
			}},
		})
	chainExpect(t, status, answer, http.StatusOK, "the agent registers the output")
	_, version = chainOrder(t, answer)

	// The agent files its self-evaluation of the acceptance condition.
	status, answer = chainRequest(t, agent, http.MethodPost, server+"/api/work-orders/"+id+"/submit",
		bearer, map[string]any{
			"expectedVersion": version,
			"acceptanceResults": []map[string]any{{
				"acceptanceId": chainAcceptanceID, "verdict": "pass",
				"note": "the chain ran through every step",
			}},
		})
	chainExpect(t, status, answer, http.StatusOK, "the agent submits the work")
	_, version = chainOrder(t, answer)

	// The agent may not judge its own work: the manual gate refuses a token.
	status, answer = chainRequest(t, agent, http.MethodPost, server+"/api/work-orders/"+id+"/review",
		bearer, map[string]any{"expectedVersion": version, "decision": "approve"})
	chainExpect(t, status, answer, http.StatusForbidden, "the gate refuses a token")

	// The human approves at the manual gate.
	status, answer = chainRequest(t, browser, http.MethodPost, server+"/api/work-orders/"+id+"/review",
		nil, map[string]any{
			"expectedVersion": version, "decision": "approve", "note": "the chain holds",
			"acceptanceResults": []map[string]any{{
				"acceptanceId": chainAcceptanceID, "verdict": "pass", "note": "seen and accepted",
			}},
		})
	chainExpect(t, status, answer, http.StatusOK, "the human approves at the gate")
	_, version = chainOrder(t, answer)

	// The state that is left behind is the result of the chain.
	status, answer = chainRequest(t, agent, http.MethodGet, server+"/api/work-orders/"+id, bearer, nil)
	chainExpect(t, status, answer, http.StatusOK, "the agent reads the finished work order")

	finalStatus := chainText(t, answer, "workOrder", "status")
	if finalStatus != domain.WorkOrderDone {
		t.Fatalf("the work order is %q, want %q", finalStatus, domain.WorkOrderDone)
	}
	finalVersion := int64(chainNumber(t, answer, "workOrder", "version"))
	if version != finalVersion {
		t.Fatalf("the work order is at version %d, want %d", finalVersion, version)
	}
	outputs := chainList(t, answer, "workOrder", "outputs")
	if len(outputs) != 1 {
		t.Errorf("the work order holds %d outputs, want 1", len(outputs))
	}
	results := chainList(t, answer, "acceptanceResults")
	if len(results) != 2 {
		t.Errorf("the work order holds %d acceptance results, want 2 (one of the agent, one of the human)", len(results))
	}
	events := chainList(t, answer, "events")
	eventTypes := make([]string, 0, len(events))
	for _, event := range events {
		holder, ok := event.(map[string]any)
		if !ok {
			t.Fatalf("an event is not an object: %v", event)
		}
		kind, _ := holder["type"].(string)
		eventTypes = append(eventTypes, kind)
	}
	wantEvents := "claim,start,submit,approve"
	if strings.Join(eventTypes, ",") != wantEvents {
		t.Errorf("the timeline holds %q, want %q", strings.Join(eventTypes, ","), wantEvents)
	}
	review := chainText(t, answer, "workOrder", "review", "decision")
	if review != "approved" {
		t.Errorf("the manual gate concluded %q, want %q", review, "approved")
	}

	// The summary is what the two databases are compared by. The lines that
	// start with a "#" say what this database is — its dialect, the
	// precision of its time columns, the shape of its ids. They differ
	// between the databases on purpose: they are the facts a reader needs to
	// tell a difference of storage from a difference of meaning. The other
	// lines are the state of the chain, and they have to be the same on
	// every database.
	summary := []string{
		"# dialect=" + dialectOf(dsn),
		"# created_at=" + timePrecisionOf(dsn),
		"# work_order_id=wo-<13 digits>-<4 digits>",
		"status=" + finalStatus,
		"version=" + fmt.Sprintf("%d", version),
		"events=" + strings.Join(eventTypes, ","),
		"acceptanceResults=" + fmt.Sprintf("%d", len(results)),
		"outputs=" + fmt.Sprintf("%d", len(outputs)),
		"review=" + review,
		// The order of a list is settled by the id, so two rows written in
		// the same millisecond come back in the same order on every
		// database.
		"order=created_at,id",
	}
	text := strings.Join(summary, "\n") + "\n"
	t.Logf("chain summary:\n%s", text)
	if path := strings.TrimSpace(os.Getenv(envE2ESummary)); path != "" {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatalf("write the summary to %s: %v", path, err)
		}
	}
}

// dialectOf names the database the chain ran on.
func dialectOf(dsn string) string {
	if repo.IsMySQLDSN(dsn) {
		return "mysql"
	}
	return "sqlite"
}

// timePrecisionOf declares the precision of the time columns of the database
// the chain ran on. The two databases do not store a timestamp the same way,
// and a reader of the summary has to know it.
func timePrecisionOf(dsn string) string {
	if repo.IsMySQLDSN(dsn) {
		return "datetime(3) (millisecond)"
	}
	return "datetime (the driver writes the whole timestamp)"
}

// TestTheMySQLStoreRoundTripsTheHardCases runs the cases MySQL handles
// differently from SQLite: a backslash inside a string literal, a text longer
// than the 64 KB of a MySQL TEXT column, and a compare-and-swap race under a
// row lock. It is skipped on every other database.
func TestTheMySQLStoreRoundTripsTheHardCases(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv(envE2EDSN))
	if dsn == "" {
		t.Skipf("%s is not set: the hard cases run against a real database only", envE2EDSN)
	}
	if !repo.IsMySQLDSN(dsn) {
		t.Skip("the hard cases are MySQL cases")
	}
	store := openChainStore(t, dsn)

	// A backslash, both kinds of quote and a character outside the basic
	// plane: the value must come back as it went in.
	title := "hard case: back\\slash \"double\" 'single' 汉字 😀"
	requirement := strings.Repeat("long requirement. ", 8000)
	if len(requirement) <= 64*1024 {
		t.Fatalf("the requirement is %d bytes, it has to be longer than a MySQL TEXT column", len(requirement))
	}
	order := domain.WorkOrder{
		ID: repo.NewWorkOrderID(), ProjectID: "hard", Title: title,
		Requirement: requirement, Status: domain.WorkOrderOpen, Version: 1,
	}
	if err := store.PutWorkOrder(order); err != nil {
		t.Fatalf("write the work order: %v", err)
	}
	read, found := store.WorkOrder(order.ID)
	if !found {
		t.Fatal("the work order was not stored")
	}
	if read.Title != title {
		t.Errorf("the title came back as %q, want %q", read.Title, title)
	}
	if read.Requirement != requirement {
		t.Errorf("the requirement came back with %d bytes, want %d", len(read.Requirement), len(requirement))
	}

	// Two writes with the same version: exactly one of them wins. On MySQL
	// this is the row lock of the guarded update.
	raced := domain.WorkOrder{
		ID: repo.NewWorkOrderID(), ProjectID: "hard", Title: "the race",
		Status: domain.WorkOrderOpen, Version: 1,
	}
	if err := store.PutWorkOrder(raced); err != nil {
		t.Fatalf("write the raced work order: %v", err)
	}
	results := make([]error, 2)
	var wait sync.WaitGroup
	for i := range results {
		wait.Add(1)
		go func(position int) {
			defer wait.Done()
			candidate := raced
			candidate.Title = fmt.Sprintf("the write of %d", position)
			_, err := store.PutWorkOrderGuarded(candidate, raced.Version)
			results[position] = err
		}(i)
	}
	wait.Wait()
	won, lost := 0, 0
	for _, err := range results {
		switch {
		case err == nil:
			won++
		case errors.Is(err, repo.ErrWorkOrderConflict):
			lost++
		default:
			t.Fatalf("a guarded write failed: %v", err)
		}
	}
	if won != 1 || lost != 1 {
		t.Errorf("%d writes won and %d lost, want one of each", won, lost)
	}
}

// openChainStore opens the database the chain runs on. The store connects
// without touching the schema: the scripts under migrations/ own the schema.
func openChainStore(t *testing.T, dsn string) *repo.Store {
	t.Helper()
	store, err := repo.Connect(dsn)
	if err != nil {
		t.Fatalf("connect to the database: %v", err)
	}
	t.Cleanup(store.Close)
	keyring, err := credcrypt.FromEnv()
	if err != nil {
		t.Fatalf("the credential keyring: %v", err)
	}
	if keyring == nil {
		t.Fatalf("%s is not set: the credentials of the account and the token cannot be sealed",
			credcrypt.EnvKeys)
	}
	store.SetCredentialKeyring(keyring)
	// The schema has to be there already: the chain proves the schema and
	// the service work together, it does not build them.
	if err := store.DB.Exec("SELECT 1 FROM `work_orders` LIMIT 1").Error; err != nil {
		t.Fatalf("the database holds no work_orders table: apply the scripts under migrations/ first: %v", err)
	}
	return store
}

// httptestServer starts the service on a real port: the chain runs over HTTP,
// not over a recorder.
func httptestServer(t *testing.T, store *repo.Store) string {
	t.Helper()
	server := httptest.NewServer(New(store, nil, nil))
	t.Cleanup(server.Close)
	return server.URL
}

// newBrowserClient builds the client of the browser side: it keeps the
// session cookie.
func newBrowserClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar}
}

// chainRequest sends one request and returns the status and the answer.
func chainRequest(t *testing.T, client *http.Client, method, url string, headers map[string]string, body any) (int, map[string]any) {
	t.Helper()
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encode the body of %s %s: %v", method, url, err)
		}
		payload = bytes.NewReader(raw)
	}
	request, err := http.NewRequest(method, url, payload)
	if err != nil {
		t.Fatalf("build %s %s: %v", method, url, err)
	}
	request.Header.Set("Content-Type", "application/json")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("send %s %s: %v", method, url, err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read the answer of %s %s: %v", method, url, err)
	}
	answer := map[string]any{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &answer); err != nil {
			t.Fatalf("the answer of %s %s is not JSON: %s", method, url, string(raw))
		}
	}
	return response.StatusCode, answer
}

// chainExpect fails the test when a step of the chain answers otherwise than
// it should.
func chainExpect(t *testing.T, status int, answer map[string]any, want int, what string) {
	t.Helper()
	if status != want {
		t.Fatalf("%s: %d, want %d: %v", what, status, want, answer)
	}
}

// chainOrder reads the id and the version of the work order of an answer.
func chainOrder(t *testing.T, answer map[string]any) (string, int64) {
	t.Helper()
	id := chainText(t, answer, "workOrder", "id")
	if id == "" {
		t.Fatalf("the work order has no id: %v", answer)
	}
	return id, int64(chainNumber(t, answer, "workOrder", "version"))
}

// chainText reads a string out of an answer.
func chainText(t *testing.T, answer map[string]any, path ...string) string {
	t.Helper()
	value := chainValue(t, answer, path...)
	text, _ := value.(string)
	return text
}

// chainNumber reads a number out of an answer.
func chainNumber(t *testing.T, answer map[string]any, path ...string) float64 {
	t.Helper()
	value := chainValue(t, answer, path...)
	number, ok := value.(float64)
	if !ok {
		t.Fatalf("%s is not a number: %v", strings.Join(path, "."), value)
	}
	return number
}

// chainList reads a list out of an answer.
func chainList(t *testing.T, answer map[string]any, path ...string) []any {
	t.Helper()
	value := chainValue(t, answer, path...)
	list, ok := value.([]any)
	if !ok {
		t.Fatalf("%s is not a list: %v", strings.Join(path, "."), value)
	}
	return list
}

// chainValue walks the path of an answer.
func chainValue(t *testing.T, answer map[string]any, path ...string) any {
	t.Helper()
	var current any = answer
	for _, name := range path {
		holder, ok := current.(map[string]any)
		if !ok {
			t.Fatalf("%s is not an object", strings.Join(path, "."))
		}
		current, ok = holder[name]
		if !ok {
			t.Fatalf("%s is missing", strings.Join(path, "."))
		}
	}
	return current
}
