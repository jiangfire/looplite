package httpapi

// Tests of the account routes (A5): the operations desk answers to a
// platform admin on a browser session — never to a token, never to a plain
// colleague. A credential lands through the same sealed path the login
// route checks against; a disabled account cannot sign in, and the admin
// cannot lock themselves out.

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestOnlyAPlatformAdminManagesAccounts(t *testing.T) {
	router, store := newTestRouter(t)
	boss := adminClient(t, router, store, "boss")
	agent := agentClient(t, router, store, "bot")
	colleague := humanClient(t, router, store, "peer")

	// The roster and every move on it answer to the admin's key alone.
	status, answer := colleague.do(http.MethodGet, "/api/users", nil)
	if status != http.StatusForbidden {
		t.Fatalf("a colleague reads the roster = %d %v, want 403", status, answer)
	}
	status, answer = agent.do(http.MethodGet, "/api/users", nil)
	if status != http.StatusForbidden {
		t.Fatalf("a token reads the roster = %d %v, want 403", status, answer)
	}
	status, answer = agent.do(http.MethodPost, "/api/users",
		map[string]any{"loginName": "x", "chineseName": "x", "password": "x"})
	if status != http.StatusForbidden {
		t.Fatalf("a token opens an account = %d %v, want 403", status, answer)
	}
	status, answer = boss.do(http.MethodGet, "/api/users", nil)
	if status != http.StatusOK || answer["total"].(float64) < 1 {
		t.Fatalf("the admin reads the roster = %d %v", status, answer)
	}
}

func TestAnAccountIsOpenedThroughTheSealedPath(t *testing.T) {
	router, store := newTestRouter(t)
	boss := adminClient(t, router, store, "boss")

	status, answer := boss.do(http.MethodPost, "/api/users", map[string]any{
		"loginName": "yun", "chineseName": "小云", "staffId": 42, "deptName": "平台组",
		"password": "first-pass", "platformAdmin": false,
	})
	if status != http.StatusCreated {
		t.Fatalf("open an account = %d %v", status, answer)
	}
	user := answer["user"].(map[string]any)
	if user["loginName"] != "yun" || user["isPlatformAdmin"] != false || user["disabledAt"] != nil {
		t.Fatalf("account = %v", user)
	}

	// The initial password signs in: the credential went through the same
	// sealed path the login route checks against.
	recorder := postLogin(t, router, `{"login":"yun","password":"first-pass"}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("the new account signs in: %d %s", recorder.Code, recorder.Body.String())
	}

	// A login name is taken once.
	status, answer = boss.do(http.MethodPost, "/api/users",
		map[string]any{"loginName": "yun", "chineseName": "再来一次", "password": "x"})
	if status != http.StatusConflict {
		t.Fatalf("a second yun = %d %v, want 409", status, answer)
	}

	// The doors name what does not fit.
	status, _ = boss.do(http.MethodPost, "/api/users",
		map[string]any{"loginName": idOf(129), "chineseName": "x", "password": "x"})
	if status != http.StatusBadRequest {
		t.Fatalf("a login name of 129 characters = %d, want 400", status)
	}
	status, _ = boss.do(http.MethodPost, "/api/users",
		map[string]any{"loginName": "y2", "chineseName": "x"})
	if status != http.StatusBadRequest {
		t.Fatalf("an account without a password = %d, want 400", status)
	}

	// A reset goes through the same path: the old key stops working, the
	// new one opens the door.
	uid := int(user["id"].(float64))
	status, answer = boss.do(http.MethodPost, fmt.Sprintf("/api/users/%d/password", uid),
		map[string]any{"password": "second-pass"})
	if status != http.StatusOK {
		t.Fatalf("reset the password = %d %v", status, answer)
	}
	recorder = postLogin(t, router, `{"login":"yun","password":"first-pass"}`)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("the old password still opens the door: %d", recorder.Code)
	}
	recorder = postLogin(t, router, `{"login":"yun","password":"second-pass"}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("the new password signs in: %d %s", recorder.Code, recorder.Body.String())
	}
	status, _ = boss.do(http.MethodPost, fmt.Sprintf("/api/users/%d/password", uid),
		map[string]any{"password": ""})
	if status != http.StatusBadRequest {
		t.Fatalf("an empty password = %d, want 400", status)
	}
	status, _ = boss.do(http.MethodPost, "/api/users/999/password",
		map[string]any{"password": "x"})
	if status != http.StatusNotFound {
		t.Fatalf("a reset for a ghost = %d, want 404", status)
	}
}

func TestAnOldSessionDiesWithTheAccount(t *testing.T) {
	router, store := newTestRouter(t)
	boss := adminClient(t, router, store, "boss")
	worker := humanClient(t, router, store, "worker")

	// The fresh session works.
	if status, _ := worker.do(http.MethodGet, "/api/work-orders", nil); status != http.StatusOK {
		t.Fatalf("a fresh session reads the board = %d", status)
	}
	status, answer := boss.do(http.MethodGet, "/api/users", nil)
	if status != http.StatusOK {
		t.Fatalf("the roster = %d %v", status, answer)
	}
	var workerID int
	for _, entry := range answer["users"].([]any) {
		u := entry.(map[string]any)
		if u["loginName"] == "worker" {
			workerID = int(u["id"].(float64))
		}
	}
	status, _ = boss.do(http.MethodPatch, fmt.Sprintf("/api/users/%d", workerID),
		map[string]any{"disabled": true})
	if status != http.StatusOK {
		t.Fatalf("disable = %d", status)
	}

	// The old cookie no longer opens anything. The session is a signed
	// name, not a live grant: caller resolution re-reads the row, so the
	// account is refused exactly like on the token side.
	status, _ = worker.do(http.MethodGet, "/api/work-orders", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("a disabled account's old session reads the board = %d, want 401", status)
	}
}

func TestDisableAnAccount(t *testing.T) {
	router, store := newTestRouter(t)
	boss := adminClient(t, router, store, "boss")
	status, answer := boss.do(http.MethodPost, "/api/users",
		map[string]any{"loginName": "temp", "chineseName": "临时的", "password": "pw-temp"})
	if status != http.StatusCreated {
		t.Fatalf("open temp = %d %v", status, answer)
	}
	uid := int(answer["user"].(map[string]any)["id"].(float64))

	// An admin cannot disable their own account, so the last key cannot
	// fall into the lock.
	status, answer = boss.do(http.MethodGet, "/api/users", nil)
	if status != http.StatusOK {
		t.Fatalf("the roster = %d %v", status, answer)
	}
	var bossID int
	for _, entry := range answer["users"].([]any) {
		u := entry.(map[string]any)
		if u["loginName"] == "boss" {
			bossID = int(u["id"].(float64))
		}
	}
	status, _ = boss.do(http.MethodPatch, fmt.Sprintf("/api/users/%d", bossID),
		map[string]any{"disabled": true})
	if status != http.StatusBadRequest {
		t.Fatalf("self-disable = %d, want 400", status)
	}

	// Disabling keeps the rows: disabled_at and disabled_by record the move.
	status, answer = boss.do(http.MethodPatch, fmt.Sprintf("/api/users/%d", uid),
		map[string]any{"disabled": true})
	if status != http.StatusOK {
		t.Fatalf("disable = %d %v", status, answer)
	}
	user := answer["user"].(map[string]any)
	if user["disabledAt"] == nil || user["disabledBy"] != "boss" {
		t.Fatalf("a disabled account = %v", user)
	}

	// The door refuses the disabled account.
	recorder := postLogin(t, router, `{"login":"temp","password":"pw-temp"}`)
	if recorder.Code != http.StatusForbidden || !strings.Contains(recorder.Body.String(), "account_disabled") {
		t.Fatalf("a disabled account signs in: %d %s", recorder.Code, recorder.Body.String())
	}

	// Enabled again, the key works.
	status, _ = boss.do(http.MethodPatch, fmt.Sprintf("/api/users/%d", uid),
		map[string]any{"disabled": false})
	if status != http.StatusOK {
		t.Fatalf("enable = %d", status)
	}
	recorder = postLogin(t, router, `{"login":"temp","password":"pw-temp"}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("the re-enabled account signs in: %d %s", recorder.Code, recorder.Body.String())
	}

	// The door names what does not parse and what does not exist.
	status, _ = boss.do(http.MethodPatch, fmt.Sprintf("/api/users/%d", uid), map[string]any{})
	if status != http.StatusBadRequest {
		t.Fatalf("a patch without disabled = %d, want 400", status)
	}
	status, _ = boss.do(http.MethodPatch, "/api/users/999",
		map[string]any{"disabled": true})
	if status != http.StatusNotFound {
		t.Fatalf("a disable of a ghost = %d, want 404", status)
	}
}
