package httpapi

// Tests of the schedule rule surface (A5-C): the rules that drop work
// orders into the pool on a cron. Reading the registry answers to any
// caller; every move on a rule answers to a platform admin on a browser
// session, and a rule that can never fire is refused at the door.

import (
	"net/http"
	"strings"
	"testing"
)

func TestScheduleRuleRoutesAnswerToTheAdminAlone(t *testing.T) {
	router, store := newTestRouter(t)
	boss := adminClient(t, router, store, "boss")
	agent := agentClient(t, router, store, "bot")
	colleague := humanClient(t, router, store, "peer")

	// Reading the registry answers to any caller, like the projects.
	if status, answer := colleague.do(http.MethodGet, "/api/schedule-rules", nil); status != http.StatusOK || answer["total"].(float64) != 0 {
		t.Fatalf("a colleague reads the rules = %d %v", status, answer)
	}
	if status, _ := agent.do(http.MethodGet, "/api/schedule-rules", nil); status != http.StatusOK {
		t.Fatalf("a token reads the rules = %d", status)
	}

	// The moves answer to the admin's key alone.
	status, _ := agent.do(http.MethodPost, "/api/schedule-rules", map[string]any{"name": "x"})
	if status != http.StatusForbidden {
		t.Fatalf("a token creates a rule = %d, want 403", status)
	}
	status, _ = colleague.do(http.MethodPost, "/api/schedule-rules", map[string]any{"name": "x"})
	if status != http.StatusForbidden {
		t.Fatalf("a colleague creates a rule = %d, want 403", status)
	}
	status, _ = colleague.do(http.MethodPatch, "/api/schedule-rules/r1", map[string]any{"enabled": false})
	if status != http.StatusForbidden {
		t.Fatalf("a colleague patches a rule = %d, want 403", status)
	}
	status, _ = colleague.do(http.MethodDelete, "/api/schedule-rules/r1", nil)
	if status != http.StatusForbidden {
		t.Fatalf("a colleague deletes a rule = %d, want 403", status)
	}
	if status, _ := boss.do(http.MethodGet, "/api/schedule-rules", nil); status != http.StatusOK {
		t.Fatalf("the admin reads the rules = %d", status)
	}
}

func TestAScheduleRuleIsCheckedAtTheDoor(t *testing.T) {
	router, store := newTestRouter(t)
	boss := adminClient(t, router, store, "boss")
	seedProject(t, store, "p1")

	status, answer := boss.do(http.MethodPost, "/api/schedule-rules", map[string]any{
		"name": "Nightly", "cron": "0 2 * * *", "projectId": "p1",
		"title": "Nightly inventory", "enabled": true,
	})
	if status != http.StatusCreated {
		t.Fatalf("create a rule = %d %v", status, answer)
	}
	rule := answer["rule"].(map[string]any)
	if rule["enabled"] != true || rule["projectId"] != "p1" || rule["nextRun"] == nil {
		t.Fatalf("an enabled rule = %v, want a projectId and a nextRun", rule)
	}
	// The id is minted by the platform, never chosen by the caller.
	if id, _ := rule["id"].(string); !strings.HasPrefix(id, "rule-") {
		t.Fatalf("the rule id = %v, want a minted rule-… id", rule["id"])
	}

	// The doors name what does not fit.
	status, _ = boss.do(http.MethodPost, "/api/schedule-rules", map[string]any{
		"name": "broken", "cron": "not a cron", "projectId": "p1", "title": "x", "enabled": true})
	if status != http.StatusBadRequest {
		t.Fatalf("a rule with an unparsable cron = %d, want 400", status)
	}
	status, _ = boss.do(http.MethodPost, "/api/schedule-rules", map[string]any{
		"name": "bare", "cron": "0 2 * * *", "enabled": true})
	if status != http.StatusBadRequest {
		t.Fatalf("an enabled rule without a project and a title = %d, want 400", status)
	}
	status, _ = boss.do(http.MethodPost, "/api/schedule-rules", map[string]any{
		"name": "ghost", "cron": "0 2 * * *", "projectId": "ghost", "title": "x", "enabled": true})
	if status != http.StatusNotFound {
		t.Fatalf("a rule on a ghost project = %d, want 404", status)
	}
	status, _ = boss.do(http.MethodPost, "/api/schedule-rules", map[string]any{
		"name": "ghosted", "cron": "0 2 * * *", "projectId": "p1", "title": "x",
		"flowTemplateId": "ghostTpl", "enabled": true})
	if status != http.StatusNotFound {
		t.Fatalf("a rule on a ghost template = %d, want 404", status)
	}
	status, _ = boss.do(http.MethodPost, "/api/schedule-rules", map[string]any{
		"name": strings.Repeat("a", 256), "cron": "0 2 * * *", "projectId": "p1",
		"title": "x", "enabled": true})
	if status != http.StatusBadRequest {
		t.Fatalf("a rule name of 256 characters = %d, want 400", status)
	}

	// A disabled rule stores without a project or a title, and carries no
	// nextRun.
	status, answer = boss.do(http.MethodPost, "/api/schedule-rules", map[string]any{
		"name": "Draft", "cron": "0 2 * * *", "enabled": false})
	if status != http.StatusCreated {
		t.Fatalf("store a draft rule = %d %v", status, answer)
	}
	draft := answer["rule"].(map[string]any)
	if draft["nextRun"] != nil || draft["lastFiredAt"] != nil {
		t.Fatalf("a draft rule carries a nextRun/lastFiredAt: %v", draft)
	}

	// A patch replaces the fields it sets; toggling enabled recomputes
	// nextRun both ways.
	id := draft["id"].(string)
	status, answer = boss.do(http.MethodPatch, "/api/schedule-rules/"+id,
		map[string]any{"enabled": true, "projectId": "p1", "title": "Draft run"})
	if status != http.StatusOK || answer["rule"].(map[string]any)["nextRun"] == nil {
		t.Fatalf("enable the draft = %d %v", status, answer)
	}
	status, answer = boss.do(http.MethodPatch, "/api/schedule-rules/"+id,
		map[string]any{"enabled": false})
	if status != http.StatusOK || answer["rule"].(map[string]any)["nextRun"] != nil {
		t.Fatalf("disable again = %d %v", status, answer)
	}
	status, _ = boss.do(http.MethodPatch, "/api/schedule-rules/ghost",
		map[string]any{"enabled": false})
	if status != http.StatusNotFound {
		t.Fatalf("a patch of a ghost = %d, want 404", status)
	}
}

func TestADeletedRuleFiresNoMore(t *testing.T) {
	router, store := newTestRouter(t)
	boss := adminClient(t, router, store, "boss")
	status, answer := boss.do(http.MethodPost, "/api/schedule-rules",
		map[string]any{"name": "Shortlived", "cron": "0 2 * * *", "enabled": false})
	if status != http.StatusCreated {
		t.Fatalf("create = %d %v", status, answer)
	}
	id := answer["rule"].(map[string]any)["id"].(string)

	status, _ = boss.do(http.MethodDelete, "/api/schedule-rules/"+id, nil)
	if status != http.StatusOK {
		t.Fatalf("delete = %d", status)
	}
	status, answer = boss.do(http.MethodGet, "/api/schedule-rules", nil)
	if status != http.StatusOK || answer["total"].(float64) != 0 {
		t.Fatalf("the list after the delete = %d %v", status, answer)
	}
	status, _ = boss.do(http.MethodDelete, "/api/schedule-rules/"+id, nil)
	if status != http.StatusNotFound {
		t.Fatalf("a second delete = %d, want 404", status)
	}
}
