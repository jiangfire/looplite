package httpapi

// The paging parity (A-PAGE). The same fixture, seeded through the same
// HTTP paths, must page the same way on SQLite and on MySQL: the page
// holds the same rows in the same order, and total and hasMore agree.
//
// The test runs against the two databases the environment names and
// compares what they said, word for word. It is skipped unless both are
// named: a test never invents a datastore. The continuous integration
// runs it in the job that already holds both databases.

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
)

const (
	// pagingLogin and pagingPassword are the test account of the paging
	// comparison. They are test values of a throwaway database, not
	// credentials of anything.
	pagingLogin    = "paging-human"
	pagingPassword = "paging-password"
)

// TestThePagingParityHoldsOnBothDatabases compares what the two databases
// answer to the same page walks.
func TestThePagingParityHoldsOnBothDatabases(t *testing.T) {
	sqliteDSN := strings.TrimSpace(os.Getenv(envParitySQLiteDSN))
	mysqlDSN := strings.TrimSpace(os.Getenv(envParityMySQLDSN))
	if sqliteDSN == "" || mysqlDSN == "" {
		t.Skipf("%s and %s are not set: the paging walks are compared on two live databases only",
			envParitySQLiteDSN, envParityMySQLDSN)
	}
	onSQLite := pagingOnDatabase(t, sqliteDSN)
	onMySQL := pagingOnDatabase(t, mysqlDSN)
	if onSQLite != onMySQL {
		t.Errorf("the two databases page the same fixture differently:\n--- sqlite\n%s\n--- mysql\n%s",
			onSQLite, onMySQL)
	}
}

// pagingOnDatabase seeds one project, five issues and four work orders on
// one database and answers what its page walks said, in a form two
// databases can be compared by: the row order (by number), the total and
// hasMore. The ids and the timestamps are left out: they carry the clock
// of the run.
func pagingOnDatabase(t *testing.T, dsn string) string {
	t.Helper()
	store := openChainStore(t, dsn)
	createAccount(t, store, pagingLogin, pagingPassword)
	projectID := "page-parity"
	seedProject(t, store, projectID)
	server := httptestServer(t, store)
	browser := newBrowserClient(t)

	status, answer := chainRequest(t, browser, http.MethodPost, server+"/api/auth/password",
		map[string]string{"Origin": server},
		map[string]any{"login": pagingLogin, "password": pagingPassword})
	chainExpect(t, status, answer, http.StatusOK, "the human signs in")
	status, answer = chainRequest(t, browser, http.MethodPost, server+"/api/auth/tokens", nil,
		map[string]any{"name": "paging"})
	chainExpect(t, status, answer, http.StatusCreated, "the human mints a token")
	token, _ := answer["plaintext"].(string)
	if token == "" {
		t.Fatal("the minted token is empty")
	}
	bearer := map[string]string{"Authorization": "Bearer " + token}

	var said strings.Builder

	// The fixture: five issues and four work orders in one project, the
	// same seeds on both databases.
	for i := 1; i <= 5; i++ {
		status, answer = chainRequest(t, browser, http.MethodPost, server+"/api/issues", nil,
			map[string]any{"projectId": projectID, "title": fmt.Sprintf("issue %d", i)})
		chainExpect(t, status, answer, http.StatusCreated, fmt.Sprintf("issue %d is filed", i))
	}
	for i := 1; i <= 4; i++ {
		status, answer = chainRequest(t, browser, http.MethodPost, server+"/api/work-orders", bearer,
			map[string]any{"projectId": projectID, "title": fmt.Sprintf("order %d", i)})
		chainExpect(t, status, answer, http.StatusCreated, fmt.Sprintf("order %d is filed", i))
	}

	// The pool walks newest first; the work order list walks by number.
	// Both walks filter to this run's project: the parity databases are
	// shared with the other steps of the job, and their rows must not
	// leak into the walk.
	walk := []string{"limit=2&offset=0", "limit=2&offset=2", "limit=2&offset=4", "limit=2&offset=5", "limit=1&offset=3"}
	for _, step := range walk {
		status, answer = chainRequest(t, browser, http.MethodGet,
			server+"/api/issues?projectId="+projectID+"&"+step, nil, nil)
		chainExpect(t, status, answer, http.StatusOK, "issues page "+step)
		fmt.Fprintf(&said, "issues %s -> %s\n", step, pagingDigest(t, answer, "issues"))

		status, answer = chainRequest(t, browser, http.MethodGet,
			server+"/api/work-orders?projectId="+projectID+"&"+step, bearer, nil)
		chainExpect(t, status, answer, http.StatusOK, "work orders page "+step)
		fmt.Fprintf(&said, "orders %s -> %s\n", step, pagingDigest(t, answer, "orders"))
	}

	// The unbounded read, the board's shape: the page holds the whole set
	// — len(items) == total — on every dialect.
	status, answer = chainRequest(t, browser, http.MethodGet,
		server+"/api/work-orders?projectId="+projectID, bearer, nil)
	chainExpect(t, status, answer, http.StatusOK, "the unbounded board read")
	numbers := pageNumbers(t, answer, "orders")
	if len(numbers) != 4 || answer["total"].(float64) != 4 {
		t.Fatalf("the unbounded read holds the whole set, got rows=%v total=%v hasMore=%v",
			numbers, answer["total"], answer["hasMore"])
	}
	fmt.Fprintf(&said, "orders unbounded -> rows=%v total=%v hasMore=%v\n",
		numbers, answer["total"], answer["hasMore"])
	return said.String()
}

// pagingDigest reduces a listing answer to the part two databases must
// agree on: the numbers in order, the total and hasMore.
func pagingDigest(t *testing.T, answer map[string]any, key string) string {
	t.Helper()
	return fmt.Sprintf("rows=%v total=%v hasMore=%v",
		pageNumbers(t, answer, key), answer["total"], answer["hasMore"])
}
