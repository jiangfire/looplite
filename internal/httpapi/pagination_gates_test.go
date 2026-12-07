package httpapi

// The paging gates (A-PAGE). Both paginated listings answer the same
// protocol: an explicit limit above the cap is refused loudly with 400,
// never clamped; offset walks the filtered set; total is the full filtered
// count; hasMore says whether another page follows. A listing without an
// explicit limit still returns the whole set, so the board's unbounded
// reads keep working — that asymmetry is deliberate (compatibility first).

import (
	"fmt"
	"testing"
)

func TestIssuePoolPagingGates(t *testing.T) {
	router, store := newTestRouter(t)
	const projectID = "pg-gates"
	seedProject(t, store, projectID)
	human := humanClient(t, router, store, "pager")
	for i := 1; i <= 5; i++ {
		code, answer := human.do("POST", "/api/issues", map[string]any{
			"projectId": projectID,
			"title":     fmt.Sprintf("issue %d", i),
		})
		if code != 201 {
			t.Fatalf("seed issue %d: status %d: %v", i, code, answer)
		}
	}

	// The loud refusals: every malformed paging parameter is a 400 with a
	// plain error message, never a silent clamp.
	for _, query := range []string{"limit=201", "limit=-1", "limit=abc", "offset=-1", "offset=abc"} {
		code, answer := human.do("GET", "/api/issues?"+query, nil)
		if code != 400 {
			t.Fatalf("GET /api/issues?%s: status %d, want 400: %v", query, code, answer)
		}
		if answer["error"] == "" {
			t.Fatalf("GET /api/issues?%s: no error message: %v", query, answer)
		}
	}
	if _, answer := human.do("GET", "/api/issues?limit=201", nil); answer["error"] != "limit must not exceed 200" {
		t.Fatalf("a limit above the cap must name the cap: %v", answer["error"])
	}

	// The page walk: two rows per page over five issues. The pool lists
	// newest first (created_at DESC, contract says "oldest last").
	code, answer := human.do("GET", "/api/issues?limit=2&offset=0", nil)
	if code != 200 {
		t.Fatalf("first page: status %d: %v", code, answer)
	}
	numbers := pageNumbers(t, answer, "issues")
	if len(numbers) != 2 || numbers[0] != 5 || numbers[1] != 4 {
		t.Fatalf("first page: want issues 5 and 4, got %v", numbers)
	}
	if answer["total"].(float64) != 5 || answer["hasMore"] != true {
		t.Fatalf("first page: total %v hasMore %v, want 5 and true", answer["total"], answer["hasMore"])
	}

	_, answer = human.do("GET", "/api/issues?limit=2&offset=2", nil)
	numbers = pageNumbers(t, answer, "issues")
	if len(numbers) != 2 || numbers[0] != 3 || numbers[1] != 2 || answer["hasMore"] != true {
		t.Fatalf("second page: want issues 3 and 2 with hasMore, got %v hasMore %v", numbers, answer["hasMore"])
	}

	_, answer = human.do("GET", "/api/issues?limit=2&offset=4", nil)
	numbers = pageNumbers(t, answer, "issues")
	if len(numbers) != 1 || numbers[0] != 1 || answer["hasMore"] != false {
		t.Fatalf("last page: want issue 1 without hasMore, got %v hasMore %v", numbers, answer["hasMore"])
	}

	_, answer = human.do("GET", "/api/issues?limit=2&offset=99", nil)
	if len(pageNumbers(t, answer, "issues")) != 0 || answer["total"].(float64) != 5 || answer["hasMore"] != false {
		t.Fatalf("a page past the end: %v", answer)
	}

	// No parameters: the whole filtered set, total included — the board
	// counts on this shape.
	_, answer = human.do("GET", "/api/issues", nil)
	if len(pageNumbers(t, answer, "issues")) != 5 || answer["total"].(float64) != 5 || answer["hasMore"] != false {
		t.Fatalf("the unbounded pool read: %v", answer)
	}
}

func TestWorkOrderListPagingGates(t *testing.T) {
	router, store := newTestRouter(t)
	const projectID = "wo-gates"
	seedProject(t, store, projectID)
	agent := agentClient(t, router, store, "pager")
	for i := 1; i <= 4; i++ {
		code, answer := agent.do("POST", "/api/work-orders", map[string]any{
			"projectId":   projectID,
			"title":       fmt.Sprintf("order %d", i),
			"requirement": "paging gate fodder",
		})
		if code != 201 {
			t.Fatalf("seed work order %d: status %d: %v", i, code, answer)
		}
	}

	for _, query := range []string{"limit=201", "limit=-1", "limit=abc", "offset=-1", "offset=abc"} {
		code, answer := agent.do("GET", "/api/work-orders?"+query, nil)
		if code != 400 {
			t.Fatalf("GET /api/work-orders?%s: status %d, want 400: %v", query, code, answer)
		}
		if answer["error"] == "" {
			t.Fatalf("GET /api/work-orders?%s: no error message: %v", query, answer)
		}
	}
	if _, answer := agent.do("GET", "/api/work-orders?limit=201", nil); answer["error"] != "limit must not exceed 200" {
		t.Fatalf("a limit above the cap must name the cap: %v", answer["error"])
	}

	code, answer := agent.do("GET", "/api/work-orders?limit=1&offset=1", nil)
	if code != 200 {
		t.Fatalf("second row: status %d: %v", code, answer)
	}
	numbers := pageNumbers(t, answer, "orders")
	if len(numbers) != 1 || numbers[0] != 2 || answer["total"].(float64) != 4 || answer["hasMore"] != true {
		t.Fatalf("the second row: want order 2, total 4, hasMore — got %v total %v hasMore %v",
			numbers, answer["total"], answer["hasMore"])
	}

	_, answer = agent.do("GET", "/api/work-orders?limit=2&offset=3", nil)
	numbers = pageNumbers(t, answer, "orders")
	if len(numbers) != 1 || numbers[0] != 4 || answer["hasMore"] != false {
		t.Fatalf("the tail: want order 4 without hasMore, got %v hasMore %v", numbers, answer["hasMore"])
	}

	// Unbounded read: len(orders) == total holds by construction — the
	// board's counters never needed a second request.
	_, answer = agent.do("GET", "/api/work-orders", nil)
	if len(pageNumbers(t, answer, "orders")) != 4 || answer["total"].(float64) != 4 || answer["hasMore"] != false {
		t.Fatalf("the unbounded board read: %v", answer)
	}
}

// pageNumbers pulls the number column out of a listing answer, in order.
func pageNumbers(t *testing.T, answer map[string]any, key string) []float64 {
	t.Helper()
	raw, ok := answer[key].([]any)
	if !ok {
		t.Fatalf("%s %v: no %s array", key, answer, key)
	}
	numbers := make([]float64, 0, len(raw))
	for _, item := range raw {
		row, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("%s row is not an object: %v", key, item)
		}
		number, ok := row["number"].(float64)
		if !ok {
			t.Fatalf("%s row has no number: %v", key, row)
		}
		numbers = append(numbers, number)
	}
	return numbers
}
