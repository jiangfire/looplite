package httpapi

// Tests of the requirement routes (A5, plan D20): reading the pool is open
// to every caller, writing it is human work on a browser session — not a
// platform-admin gate, just a person. The state machine, the CAS guard and
// the traceability to work orders hold on the wire.

import (
	"fmt"
	"net/http"
	"testing"
)

func TestTheRequirementPoolAnswersToTheRightCallers(t *testing.T) {
	router, store := newTestRouter(t)
	agent := agentClient(t, router, store, "bot")
	colleague := humanClient(t, router, store, "peer")

	// The pool is open to read for every caller.
	status, answer := agent.do(http.MethodGet, "/api/issues", nil)
	if status != http.StatusOK || answer["total"].(float64) != 0 {
		t.Fatalf("a token reads the pool = %d %v", status, answer)
	}

	// Filing is everyday human work: a colleague may (the ghost project
	// proves the route let them through), a token may not.
	status, answer = agent.do(http.MethodPost, "/api/issues", map[string]any{
		"projectId": "apollo", "title": "from a token",
	})
	if status != http.StatusForbidden {
		t.Fatalf("a token files an issue = %d %v, want 403", status, answer)
	}
	status, answer = colleague.do(http.MethodPost, "/api/issues", map[string]any{
		"projectId": "apollo", "title": "from a colleague",
	})
	if status != http.StatusNotFound {
		t.Fatalf("a colleague files an issue = %d %v, want 404 (ghost project)", status, answer)
	}
}

func TestAnIssueIsFiledCheckedAndTraced(t *testing.T) {
	router, store := newTestRouter(t)
	human := humanClient(t, router, store, "lead")
	seedProject(t, store, "apollo")

	// The door refuses the shapes the columns cannot hold, naming the field.
	status, answer := human.do(http.MethodPost, "/api/issues", map[string]any{
		"projectId": "ghost", "title": "ghost project",
	})
	if status != http.StatusNotFound {
		t.Fatalf("file on a ghost project = %d %v, want 404", status, answer)
	}
	status, _ = human.do(http.MethodPost, "/api/issues", map[string]any{
		"projectId": idOf(129), "title": "too long",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("a project id of 129 characters = %d, want 400", status)
	}
	status, _ = human.do(http.MethodPost, "/api/issues", map[string]any{"projectId": "apollo"})
	if status != http.StatusBadRequest {
		t.Fatalf("an issue without a title = %d, want 400", status)
	}

	// A filing comes back open, numbered, with the moves the status allows.
	status, answer = human.do(http.MethodPost, "/api/issues", map[string]any{
		"projectId": "apollo", "title": "the manual", "description": "write it", "assignee": "lead",
	})
	if status != http.StatusCreated {
		t.Fatalf("file = %d %v", status, answer)
	}
	issue := answer["issue"].(map[string]any)
	id := issue["id"].(string)
	if id == "" || issue["status"] != "open" || issue["number"].(float64) != 1 || issue["version"].(float64) != 1 {
		t.Fatalf("issue = %v", issue)
	}
	actions := issue["actions"].([]any)
	if len(actions) != 2 || actions[0] != "start" || actions[1] != "cancel" {
		t.Fatalf("actions = %v", actions)
	}

	// The thread takes a comment.
	status, answer = human.do(http.MethodPost, fmt.Sprintf("/api/issues/%s/comments", id),
		map[string]any{"body": "on it"})
	if status != http.StatusCreated {
		t.Fatalf("comment = %d %v", status, answer)
	}

	// A stale move is a conflict, not a silent merge.
	status, answer = human.do(http.MethodPatch, fmt.Sprintf("/api/issues/%s", id), map[string]any{
		"expectedVersion": 99, "status": "in_progress",
	})
	if status != http.StatusConflict {
		t.Fatalf("a stale move = %d %v, want 409", status, answer)
	}

	// One rung at a time, and a move carries no field edits.
	status, answer = human.do(http.MethodPatch, fmt.Sprintf("/api/issues/%s", id), map[string]any{
		"expectedVersion": 1, "status": "done",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("open moved straight to done = %d %v, want 400", status, answer)
	}
	status, answer = human.do(http.MethodPatch, fmt.Sprintf("/api/issues/%s", id), map[string]any{
		"expectedVersion": 1, "status": "in_progress", "title": "sneaked",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("a move with edits = %d %v, want 400", status, answer)
	}

	// The ladder, rung by rung; the version climbs with it.
	status, answer = human.do(http.MethodPatch, fmt.Sprintf("/api/issues/%s", id), map[string]any{
		"expectedVersion": 1, "status": "in_progress",
	})
	if status != http.StatusOK || answer["issue"].(map[string]any)["status"] != "in_progress" {
		t.Fatalf("start = %d %v", status, answer)
	}
	if moved := answer["issue"].(map[string]any); moved["version"].(float64) != 2 {
		t.Fatalf("version = %v, want 2", moved["version"])
	}

	// An edit rewrites the fields and clears the assignee with an empty string.
	status, answer = human.do(http.MethodPatch, fmt.Sprintf("/api/issues/%s", id), map[string]any{
		"expectedVersion": 2, "title": "the manual, revised", "assignee": "",
	})
	if status != http.StatusOK || answer["issue"].(map[string]any)["assignee"] != "" {
		t.Fatalf("edit = %d %v", status, answer)
	}

	// Done is done: the ladder ends and offers no reopen.
	status, _ = human.do(http.MethodPatch, fmt.Sprintf("/api/issues/%s", id), map[string]any{
		"expectedVersion": 3, "status": "done",
	})
	if status != http.StatusOK {
		t.Fatalf("done = %d", status)
	}
	status, _ = human.do(http.MethodPatch, fmt.Sprintf("/api/issues/%s", id), map[string]any{
		"expectedVersion": 4, "status": "open",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("a done issue reopened = %d, want 400", status)
	}

	// The detail answers with the thread and the timeline in order.
	status, answer = human.do(http.MethodGet, fmt.Sprintf("/api/issues/%s", id), nil)
	if status != http.StatusOK {
		t.Fatalf("detail = %d %v", status, answer)
	}
	if len(answer["comments"].([]any)) != 1 || len(answer["events"].([]any)) != 2 {
		t.Fatalf("detail = %v", answer)
	}

	// The work order carries the issue back: the pool traces into the board.
	status, answer = human.do(http.MethodPost, "/api/work-orders", map[string]any{
		"projectId": "apollo", "title": "write the manual", "issueId": id,
	})
	if status != http.StatusCreated {
		t.Fatalf("order with an issue = %d %v", status, answer)
	}
	derived := answer["workOrder"].(map[string]any)["id"].(string)

	// A decoy without the issue keeps the trace honest: with two orders in
	// the pool, a passing total can only come from the filter actually
	// restricting the listing, never from an accidentally small pool.
	status, _ = human.do(http.MethodPost, "/api/work-orders", map[string]any{
		"projectId": "apollo", "title": "unrelated chore",
	})
	if status != http.StatusCreated {
		t.Fatalf("decoy order = %d", status)
	}
	status, answer = human.do(http.MethodGet, fmt.Sprintf("/api/work-orders?issueId=%s", id), nil)
	if status != http.StatusOK || answer["total"].(float64) != 1 {
		t.Fatalf("traceability = %d %v", status, answer)
	}
	if traced := answer["orders"].([]any)[0].(map[string]any); traced["id"] != derived || traced["issueId"] != id {
		t.Fatalf("traced = %v, want the derived order %s", traced["id"], derived)
	}
	status, answer = human.do(http.MethodGet, "/api/work-orders?issueId=issue-none", nil)
	if status != http.StatusOK || answer["total"].(float64) != 0 {
		t.Fatalf("a foreign issue traces to nothing = %d %v", status, answer)
	}
}
