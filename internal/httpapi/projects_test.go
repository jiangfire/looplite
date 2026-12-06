package httpapi

// Tests of the project routes (A5): the registry answers to every caller,
// and the operations desk on it answers to a platform admin on a browser
// session — never to a token, never to a plain colleague. A new work order
// names a project that exists; a typo is refused, not stored.

import (
	"fmt"
	"net/http"
	"testing"

	"looplite/internal/domain"
	"looplite/internal/repo"

	"github.com/gin-gonic/gin"
)

// adminClient signs an account in whose platform role is the admin.
func adminClient(t *testing.T, router *gin.Engine, store *repo.Store, login string) apiClient {
	t.Helper()
	user := createAccount(t, store, login, "pw-"+login)
	if err := store.SetUserPlatformRole(user.ID, domain.PlatformRoleAdmin); err != nil {
		t.Fatal(err)
	}
	recorder := postLogin(t, router, fmt.Sprintf(`{"login":%q,"password":%q}`, login, "pw-"+login))
	if recorder.Code != http.StatusOK {
		t.Fatalf("login of %s: %d %s", login, recorder.Code, recorder.Body.String())
	}
	var session *http.Cookie
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == sessionCookieName {
			session = cookie
		}
	}
	if session == nil {
		t.Fatalf("no session cookie for %s", login)
	}
	return apiClient{t: t, router: router, cookie: session}
}

func TestProjectRoutesOpenTheRegistryToTheAdminOnly(t *testing.T) {
	router, store := newTestRouter(t)
	boss := adminClient(t, router, store, "boss")
	agent := agentClient(t, router, store, "bot")
	colleague := humanClient(t, router, store, "peer")

	// The registry is open to read for every caller.
	status, answer := agent.do(http.MethodGet, "/api/projects", nil)
	if status != http.StatusOK || answer["total"].(float64) != 0 {
		t.Fatalf("a token reads the registry = %d %v", status, answer)
	}

	// Opening one is the admin's move alone.
	status, answer = colleague.do(http.MethodPost, "/api/projects", map[string]any{"id": "apollo", "name": "Apollo"})
	if status != http.StatusForbidden {
		t.Fatalf("a colleague opens a project = %d %v, want 403", status, answer)
	}
	status, answer = agent.do(http.MethodPost, "/api/projects", map[string]any{"id": "apollo", "name": "Apollo"})
	if status != http.StatusForbidden {
		t.Fatalf("a token opens a project = %d %v, want 403", status, answer)
	}
	status, answer = boss.do(http.MethodPost, "/api/projects",
		map[string]any{"id": "apollo", "name": " Apollo ", "description": "the moon shot"})
	if status != http.StatusCreated {
		t.Fatalf("the admin opens a project = %d %v", status, answer)
	}
	project := answer["project"].(map[string]any)
	if project["id"] != "apollo" || project["name"] != "Apollo" {
		t.Fatalf("project = %v", project)
	}

	// The registry answers with what was opened.
	status, answer = agent.do(http.MethodGet, "/api/projects", nil)
	if status != http.StatusOK || answer["total"].(float64) != 1 {
		t.Fatalf("registry = %d %v", status, answer)
	}

	// A project is opened once.
	status, answer = boss.do(http.MethodPost, "/api/projects", map[string]any{"id": "apollo", "name": "again"})
	if status != http.StatusConflict {
		t.Fatalf("a second apollo = %d %v, want 409", status, answer)
	}

	// The door refuses what the columns cannot hold, naming the field.
	status, answer = boss.do(http.MethodPost, "/api/projects", map[string]any{"id": idOf(129), "name": "x"})
	if status != http.StatusBadRequest {
		t.Fatalf("an id of 129 characters = %d %v, want 400", status, answer)
	}
	status, answer = boss.do(http.MethodPost, "/api/projects", map[string]any{"id": "x", "name": ""})
	if status != http.StatusBadRequest {
		t.Fatalf("a project without a name = %d %v, want 400", status, answer)
	}

	// The admin renames; the id is fixed at birth.
	status, answer = boss.do(http.MethodPatch, "/api/projects/apollo", map[string]any{"name": "Artemis"})
	if status != http.StatusOK || answer["project"].(map[string]any)["name"] != "Artemis" {
		t.Fatalf("rename = %d %v", status, answer)
	}
	status, answer = boss.do(http.MethodPatch, "/api/projects/ghost", map[string]any{"name": "x"})
	if status != http.StatusNotFound {
		t.Fatalf("rename of a ghost = %d %v, want 404", status, answer)
	}
}

func TestANewWorkOrderNamesAnExistingProject(t *testing.T) {
	router, store := newTestRouter(t)
	human := humanClient(t, router, store, "lead")

	// A typo is refused instead of splitting the board in two.
	status, answer := human.do(http.MethodPost, "/api/work-orders", map[string]any{
		"projectId": "apolol", "title": "the typo",
	})
	if status != http.StatusNotFound {
		t.Fatalf("create on a ghost project = %d %v, want 404", status, answer)
	}
	if message, _ := answer["error"].(string); message != `project "apolol" does not exist` {
		t.Fatalf("the refusal names the project: %v", answer)
	}

	seedProject(t, store, "apollo")
	status, answer = human.do(http.MethodPost, "/api/work-orders", map[string]any{
		"projectId": "apollo", "title": "the real one",
	})
	if status != http.StatusCreated {
		t.Fatalf("create = %d %v", status, answer)
	}
}
