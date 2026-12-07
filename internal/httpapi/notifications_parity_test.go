package httpapi

// The mention parity (A-MENTIONS). The same fixture, seeded through the
// same HTTP paths, must mint the same notifications on SQLite and on
// MySQL: one entry for the existing recipient, none for the author or an
// unknown login, and the unread count drops by the same mark.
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
	// mentionLogin and mentionPassword are the test accounts of the mention
	// comparison. They are test values of a throwaway database, not
	// credentials of anything.
	mentionLogin    = "mention-human"
	mentionPassword = "mention-password"
)

// TestTheMentionInboxIsTheSameOnBothDatabases compares what the two
// databases minted for the same comment.
func TestTheMentionInboxIsTheSameOnBothDatabases(t *testing.T) {
	sqliteDSN := strings.TrimSpace(os.Getenv(envParitySQLiteDSN))
	mysqlDSN := strings.TrimSpace(os.Getenv(envParityMySQLDSN))
	if sqliteDSN == "" || mysqlDSN == "" {
		t.Skipf("%s and %s are not set: the mention inbox is compared on two live databases only",
			envParitySQLiteDSN, envParityMySQLDSN)
	}
	onSQLite := mentionOnDatabase(t, sqliteDSN)
	onMySQL := mentionOnDatabase(t, mysqlDSN)
	if onSQLite != onMySQL {
		t.Errorf("the two databases mint notifications differently:\n--- sqlite\n%s\n--- mysql\n%s",
			onSQLite, onMySQL)
	}
}

// mentionOnDatabase seeds one project and one order on one database,
// posts a comment that calls out an existing peer twice, an unknown login
// and the author itself, then reads both inboxes and answers what they
// said: the recipients, the unread counts and the state after the mark.
// The ids and the timestamps are left out: they carry the clock of the run.
func mentionOnDatabase(t *testing.T, dsn string) string {
	t.Helper()
	store := openChainStore(t, dsn)
	createAccount(t, store, mentionLogin, mentionPassword)
	peer := mentionLogin + "-peer"
	peerPassword := mentionPassword + "-peer"
	createAccount(t, store, peer, peerPassword)
	projectID := "mention-parity"
	seedProject(t, store, projectID)
	server := httptestServer(t, store)
	browser := newBrowserClient(t)

	status, answer := chainRequest(t, browser, http.MethodPost, server+"/api/auth/password",
		map[string]string{"Origin": server},
		map[string]any{"login": mentionLogin, "password": mentionPassword})
	chainExpect(t, status, answer, http.StatusOK, "the author signs in")

	status, answer = chainRequest(t, browser, http.MethodPost, server+"/api/work-orders", nil,
		map[string]any{"projectId": projectID, "title": "mention parity order"})
	chainExpect(t, status, answer, http.StatusCreated, "the order is filed")
	orderID := answer["workOrder"].(map[string]any)["id"].(string)

	// The comment mentions the existing peer twice, an unknown login and
	// the author itself: exactly one entry must land, for the peer.
	status, answer = chainRequest(t, browser, http.MethodPost,
		server+"/api/work-orders/"+orderID+"/comments", nil,
		map[string]any{"body": "@" + peer + " 数据齐了，@" + peer + " 再提一次，@ghost 和 @" + mentionLogin + " 不用动"})
	chainExpect(t, status, answer, http.StatusCreated, "the comment is posted")

	var said strings.Builder
	fmt.Fprintf(&said, "author inbox -> %s\n", mentionDigest(t, browser, server, mentionLogin, mentionPassword))
	fmt.Fprintf(&said, "peer inbox -> %s\n", mentionDigest(t, browser, server, peer, peerPassword))

	// The peer marks the entry read on their own inbox; the count drops on
	// both databases the same way.
	status, answer = chainRequest(t, browser, http.MethodGet, server+"/api/notifications", nil, nil)
	chainExpect(t, status, answer, http.StatusOK, "the peer reads the inbox before marking")
	id := answer["notifications"].([]any)[0].(map[string]any)["id"].(string)
	status, answer = chainRequest(t, browser, http.MethodPost,
		server+"/api/notifications/"+id+"/read", nil, nil)
	chainExpect(t, status, answer, http.StatusOK, "the peer marks the entry read")
	fmt.Fprintf(&said, "peer inbox after the mark -> %s\n", mentionDigest(t, browser, server, peer, peerPassword))
	return said.String()
}

// mentionDigest signs in as one account and reduces their inbox to what
// two databases must agree on: the recipients in order and the unread
// count.
func mentionDigest(t *testing.T, browser *http.Client, server, login, password string) string {
	t.Helper()
	status, answer := chainRequest(t, browser, http.MethodPost, server+"/api/auth/password",
		map[string]string{"Origin": server},
		map[string]any{"login": login, "password": password})
	chainExpect(t, status, answer, http.StatusOK, "sign in as "+login)
	status, answer = chainRequest(t, browser, http.MethodGet, server+"/api/notifications", nil, nil)
	chainExpect(t, status, answer, http.StatusOK, "the inbox of "+login)
	entries := answer["notifications"].([]any)
	recipients := make([]string, 0, len(entries))
	for _, item := range entries {
		recipients = append(recipients, item.(map[string]any)["recipient"].(string))
	}
	return fmt.Sprintf("entries=%v unread=%v", recipients, answer["unread"])
}
