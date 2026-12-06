package httpapi

// The id limits must hold on every database. The same request must get the
// same answer on SQLite and on MySQL: an id that does not fit the column it
// lands in is refused on both, and an id at the limit is accepted on both.
//
// The test runs against the two databases the environment names and compares
// what they said, word for word. It is skipped unless both are named: a test
// never invents a datastore. The continuous integration runs it in the job
// that already holds both databases.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"looplite/internal/domain"
)

const (
	// envParitySQLiteDSN and envParityMySQLDSN name the two databases the
	// limits are compared on.
	envParitySQLiteDSN = "LOOPLITE_PARITY_SQLITE_DSN"
	envParityMySQLDSN  = "LOOPLITE_PARITY_MYSQL_DSN"

	// limitsLogin and limitsPassword are the test account of the comparison.
	// They are test values of a throwaway database, not credentials of
	// anything.
	limitsLogin    = "limits-human"
	limitsPassword = "limits-password"
)

// TestTheIDLimitsAreTheSameOnBothDatabases compares what the two databases
// answer to the same requests.
func TestTheIDLimitsAreTheSameOnBothDatabases(t *testing.T) {
	sqliteDSN := strings.TrimSpace(os.Getenv(envParitySQLiteDSN))
	mysqlDSN := strings.TrimSpace(os.Getenv(envParityMySQLDSN))
	if sqliteDSN == "" || mysqlDSN == "" {
		t.Skipf("%s and %s are not set: the limits are compared on two live databases only",
			envParitySQLiteDSN, envParityMySQLDSN)
	}
	onSQLite := limitsOnDatabase(t, sqliteDSN)
	onMySQL := limitsOnDatabase(t, mysqlDSN)
	if onSQLite != onMySQL {
		t.Errorf("the two databases answer the same requests differently:\n--- sqlite\n%s\n--- mysql\n%s",
			onSQLite, onMySQL)
	}
}

// limitsOnDatabase runs the requests on one database and answers what it
// said, in a form two databases can be compared by: the statuses, the
// refusals word for word, and the value that was stored. The order id and
// the version are left out: they carry the clock of the run.
func limitsOnDatabase(t *testing.T, dsn string) string {
	t.Helper()
	store := openChainStore(t, dsn)
	createAccount(t, store, limitsLogin, limitsPassword)
	// The projects the orders of this walk reference must exist (A5).
	for _, id := range []string{"limits", strings.Repeat("a", 128)} {
		if err := store.PutProject(domain.Project{ID: id, Name: "Project " + id}); err != nil {
			t.Fatal(err)
		}
	}
	server := httptestServer(t, store)
	browser := newBrowserClient(t)

	status, answer := chainRequest(t, browser, http.MethodPost, server+"/api/auth/password",
		map[string]string{"Origin": server},
		map[string]any{"login": limitsLogin, "password": limitsPassword})
	chainExpect(t, status, answer, http.StatusOK, "the human signs in")
	status, answer = chainRequest(t, browser, http.MethodPost, server+"/api/auth/tokens", nil,
		map[string]any{"name": "limits"})
	chainExpect(t, status, answer, http.StatusCreated, "the human mints a token")
	token, _ := answer["plaintext"].(string)
	if token == "" {
		t.Fatal("the minted token is empty")
	}
	agent := &http.Client{}
	bearer := map[string]string{"Authorization": "Bearer " + token}

	// A token name that does not fit its column.
	status, refused := chainRequest(t, browser, http.MethodPost, server+"/api/auth/tokens", nil,
		map[string]any{"name": strings.Repeat("a", 129)})
	if status != http.StatusBadRequest {
		t.Fatalf("a token name of 129 characters = %d %v, want 400", status, refused)
	}
	refusedTokenName := bodyOf(t, refused)

	// A token name at the limit: the column takes it.
	status, answer = chainRequest(t, browser, http.MethodPost, server+"/api/auth/tokens", nil,
		map[string]any{"name": strings.Repeat("a", 128)})
	chainExpect(t, status, answer, http.StatusCreated, "a token name of 128 characters is accepted")
	tokenName, _ := answer["token"].(map[string]any)["name"].(string)
	if tokenName != strings.Repeat("a", 128) {
		t.Fatalf("the token carries the name %q", tokenName)
	}

	// An acceptance id that does not fit the column it lands in.
	status, refused = chainRequest(t, browser, http.MethodPost, server+"/api/work-orders", nil,
		map[string]any{
			"projectId": "limits", "title": "the id that does not fit",
			"acceptance": []map[string]any{{"id": strings.Repeat("a", 65), "title": "too long"}},
		})
	if status != http.StatusBadRequest {
		t.Fatalf("an acceptance id of 65 characters = %d %v, want 400", status, refused)
	}
	refusedBody := bodyOf(t, refused)

	// An acceptance id at the limit: the column takes it.
	status, answer = chainRequest(t, browser, http.MethodPost, server+"/api/work-orders", nil,
		map[string]any{
			"projectId": "limits", "title": "the id at the limit",
			"acceptance": []map[string]any{{"id": strings.Repeat("a", 64), "title": "at the limit", "required": true}},
		})
	chainExpect(t, status, answer, http.StatusCreated, "an acceptance id of 64 characters is accepted")
	id, version := chainOrder(t, answer)
	conditions, _ := answer["workOrder"].(map[string]any)["acceptance"].([]any)
	if len(conditions) != 1 {
		t.Fatalf("the order carries the conditions %v", conditions)
	}
	stored, _ := conditions[0].(map[string]any)["id"].(string)
	if stored != strings.Repeat("a", 64) {
		t.Fatalf("the order carries the acceptance id %q", stored)
	}

	// A project and a title at their limits: the columns take them.
	status, answer = chainRequest(t, browser, http.MethodPost, server+"/api/work-orders", nil,
		map[string]any{"projectId": strings.Repeat("a", 128), "title": strings.Repeat("a", 255)})
	chainExpect(t, status, answer, http.StatusCreated, "a project and a title at the limits are accepted")
	handover, handoverVersion := chainOrder(t, answer)
	storedOrder := answer["workOrder"].(map[string]any)
	if storedOrder["projectId"] != strings.Repeat("a", 128) || storedOrder["title"] != strings.Repeat("a", 255) {
		t.Fatalf("the order carries the project %v and the title %v", storedOrder["projectId"], storedOrder["title"])
	}

	// The agent holds the order and files its self-evaluation.
	status, answer = chainRequest(t, agent, http.MethodPost, server+"/api/work-orders/"+id+"/claim",
		bearer, map[string]any{"expectedVersion": version})
	chainExpect(t, status, answer, http.StatusOK, "the agent claims the order")
	_, version = chainOrder(t, answer)

	// The agent starts the work: the submission moves an order that is in
	// progress, not one that is only claimed.
	status, answer = chainRequest(t, agent, http.MethodPatch, server+"/api/work-orders/"+id,
		bearer, map[string]any{"expectedVersion": version, "action": "start", "body": "the work begins"})
	chainExpect(t, status, answer, http.StatusOK, "the agent starts the work")
	_, version = chainOrder(t, answer)

	// An output kind that does not fit its column.
	status, refused = chainRequest(t, agent, http.MethodPost, server+"/api/work-orders/"+id+"/outputs",
		bearer, map[string]any{
			"expectedVersion": version,
			"outputs":         []map[string]any{{"kind": strings.Repeat("a", 33), "title": "too long"}},
		})
	if status != http.StatusBadRequest {
		t.Fatalf("an output kind of 33 characters = %d %v, want 400", status, refused)
	}
	refusedOutput := bodyOf(t, refused)

	// Outputs at their limits: the columns take them.
	status, answer = chainRequest(t, agent, http.MethodPost, server+"/api/work-orders/"+id+"/outputs",
		bearer, map[string]any{
			"expectedVersion": version,
			"outputs": []map[string]any{
				{"kind": strings.Repeat("a", 32), "title": strings.Repeat("a", 255), "url": strings.Repeat("a", 1024)},
			},
		})
	chainExpect(t, status, answer, http.StatusOK, "outputs at their limits are accepted")
	_, version = chainOrder(t, answer)

	// A claimant that does not fit the holder column: the human hands the
	// order over, the refusal comes before the handover.
	status, refused = chainRequest(t, browser, http.MethodPost, server+"/api/work-orders/"+handover+"/claim", nil,
		map[string]any{"expectedVersion": handoverVersion, "claimant": strings.Repeat("a", 129)})
	if status != http.StatusBadRequest {
		t.Fatalf("a claimant of 129 characters = %d %v, want 400", status, refused)
	}
	refusedClaimant := bodyOf(t, refused)

	// A claimant at the limit: the column takes it.
	status, answer = chainRequest(t, browser, http.MethodPost, server+"/api/work-orders/"+handover+"/claim", nil,
		map[string]any{"expectedVersion": handoverVersion, "claimant": strings.Repeat("a", 128)})
	chainExpect(t, status, answer, http.StatusOK, "a claimant of 128 characters is accepted")
	holder, _ := answer["workOrder"].(map[string]any)["claimedBy"].(string)
	if holder != strings.Repeat("a", 128) {
		t.Fatalf("the order is held by %q", holder)
	}

	// An acceptance id that does not fit, in the verdict of the agent.
	status, refused = chainRequest(t, agent, http.MethodPost, server+"/api/work-orders/"+id+"/submit",
		bearer, map[string]any{
			"expectedVersion": version,
			"acceptanceResults": []map[string]any{
				{"acceptanceId": strings.Repeat("a", 65), "verdict": "pass"},
			},
		})
	if status != http.StatusBadRequest {
		t.Fatalf("an acceptance id of 65 characters in a submission = %d %v, want 400", status, refused)
	}
	refusedVerdict := bodyOf(t, refused)

	// The same verdict with an id at the limit: the column takes it.
	status, answer = chainRequest(t, agent, http.MethodPost, server+"/api/work-orders/"+id+"/submit",
		bearer, map[string]any{
			"expectedVersion": version,
			"acceptanceResults": []map[string]any{
				{"acceptanceId": strings.Repeat("a", 64), "verdict": "pass"},
			},
		})
	chainExpect(t, status, answer, http.StatusOK,
		"an acceptance id of 64 characters in a submission is accepted")

	return fmt.Sprintf("refused token name: %d %s\nstored token name: %s\n"+
		"refused: %d %s\nrefused output kind: %d %s\nrefused claimant: %d %s\n"+
		"refused verdict: %d %s\nstored: %s\n",
		http.StatusBadRequest, refusedTokenName, tokenName,
		http.StatusBadRequest, refusedBody,
		http.StatusBadRequest, refusedOutput,
		http.StatusBadRequest, refusedClaimant,
		http.StatusBadRequest, refusedVerdict,
		stored)
}

// bodyOf answers the body of a reply as it went over the wire, so two
// databases can be compared word for word.
func bodyOf(t *testing.T, answer map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
