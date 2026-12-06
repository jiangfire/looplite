package httpapi

// The ids a caller gives are bounded by the columns they land in. A value
// that does not fit is refused at the entry, with the name of the field the
// caller wrote and the limit it broke — and both exits of the platform
// answer the same way, because both go through the same handler.
//
// The tests below hold three things together: the refusal, the name in the
// message, and the value at the limit, which has to be accepted.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"looplite/internal/application"
	"looplite/internal/mcpserver"
)

// idOf builds an id of n characters.
func idOf(n int) string {
	return strings.Repeat("a", n)
}

// TestTheIDsThatDoNotFitAreRefused holds the refusal of every id a caller
// gives: the message names the field the caller wrote and the limit of the
// column it lands in.
func TestTheIDsThatDoNotFitAreRefused(t *testing.T) {
	router, store := newTestRouter(t)
	human := humanClient(t, router, store, "lead")
	agent := agentClient(t, router, store, "bot")

	// The work order the agent writes back to.
	status, answer := human.do(http.MethodPost, "/api/work-orders", map[string]any{
		"projectId": "p1", "title": "the order",
		"acceptance": []map[string]any{{"id": "a1", "title": "the condition", "required": true}},
	})
	if status != http.StatusCreated {
		t.Fatalf("create = %d %v", status, answer)
	}
	order := answer["workOrder"].(map[string]any)
	id := order["id"].(string)
	version := order["version"].(float64)
	status, answer = agent.do(http.MethodPost, "/api/work-orders/"+id+"/claim",
		map[string]any{"expectedVersion": version})
	if status != http.StatusOK {
		t.Fatalf("claim = %d %v", status, answer)
	}
	version = answer["version"].(float64)

	cases := []struct {
		name   string
		method string
		path   string
		body   map[string]any
		who    apiClient
		field  string
		limit  int
	}{
		{
			name: "the issue id", method: http.MethodPost, path: "/api/work-orders", who: human,
			body:  map[string]any{"projectId": "p1", "title": "t", "issueId": idOf(65)},
			field: "issueId",
			limit: 64,
		},
		{
			name: "the parent issue id", method: http.MethodPost, path: "/api/work-orders", who: human,
			body:  map[string]any{"projectId": "p1", "title": "t", "parentIssueId": idOf(65)},
			field: "parentIssueId",
			limit: 64,
		},
		{
			name: "the source work order id", method: http.MethodPost, path: "/api/work-orders", who: human,
			body:  map[string]any{"projectId": "p1", "title": "t", "sourceWorkOrderId": idOf(65)},
			field: "sourceWorkOrderId",
			limit: 64,
		},
		{
			name: "the flow template id", method: http.MethodPost, path: "/api/work-orders", who: human,
			body:  map[string]any{"projectId": "p1", "title": "t", "flowTemplateId": idOf(129)},
			field: "flowTemplateId",
			limit: 128,
		},
		{
			name: "the acceptance id of an opened order", method: http.MethodPost, path: "/api/work-orders", who: human,
			body: map[string]any{"projectId": "p1", "title": "t",
				"acceptance": []map[string]any{{"id": idOf(65), "title": "the condition"}}},
			field: "acceptance[0].id",
			limit: 64,
		},
		{
			name: "the acceptance id of an edited order", method: http.MethodPatch,
			path: "/api/work-orders/" + id, who: human,
			body: map[string]any{"expectedVersion": version,
				"acceptance": []map[string]any{{"id": idOf(65), "title": "the condition"}}},
			field: "acceptance[0].id",
			limit: 64,
		},
		{
			name: "the acceptance id of a write-back", method: http.MethodPatch,
			path: "/api/work-orders/" + id, who: agent,
			body: map[string]any{"expectedVersion": version, "action": "acceptance",
				"acceptanceResults": []map[string]any{{"acceptanceId": idOf(65), "verdict": "pass"}}},
			field: "acceptanceResults[0].acceptanceId",
			limit: 64,
		},
		{
			name: "the acceptance id of a submission", method: http.MethodPost,
			path: "/api/work-orders/" + id + "/submit", who: agent,
			body: map[string]any{"expectedVersion": version,
				"acceptanceResults": []map[string]any{{"acceptanceId": idOf(65), "verdict": "pass"}}},
			field: "acceptanceResults[0].acceptanceId",
			limit: 64,
		},
		{
			name: "the acceptance id of a verdict", method: http.MethodPost,
			path: "/api/work-orders/" + id + "/review", who: human,
			body: map[string]any{"expectedVersion": version, "decision": "approve",
				"acceptanceResults": []map[string]any{{"acceptanceId": idOf(65), "verdict": "pass"}}},
			field: "acceptanceResults[0].acceptanceId",
			limit: 64,
		},
		{
			name: "the id of a published resource", method: http.MethodPost, path: "/api/resources", who: human,
			body:  map[string]any{"type": "skill", "id": idOf(129), "content": "the skill"},
			field: "id",
			limit: 128,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			status, answer := test.who.do(test.method, test.path, test.body)
			if status != http.StatusBadRequest {
				t.Fatalf("%s = %d %v, want 400", test.name, status, answer)
			}
			message, _ := answer["error"].(string)
			if !strings.Contains(message, test.field) {
				t.Errorf("the message does not name the field %q: %q", test.field, message)
			}
			if !strings.Contains(message, fmt.Sprint(test.limit)) {
				t.Errorf("the message does not carry the limit %d: %q", test.limit, message)
			}
			if answer["field"] != test.field {
				t.Errorf("the answer names the field %v, want %q", answer["field"], test.field)
			}
			if answer["limit"] != float64(test.limit) {
				t.Errorf("the answer carries the limit %v, want %d", answer["limit"], test.limit)
			}
		})
	}
}

// TestAnIDAtTheLimitIsAccepted holds the other half of the rule: an id that
// fits the column is accepted, on the length the contract declares.
func TestAnIDAtTheLimitIsAccepted(t *testing.T) {
	router, store := newTestRouter(t)
	human := humanClient(t, router, store, "lead")

	acceptance := idOf(64)
	status, answer := human.do(http.MethodPost, "/api/work-orders", map[string]any{
		"projectId": "p1", "title": "the order",
		"acceptance": []map[string]any{{"id": acceptance, "title": "the condition", "required": true}},
	})
	if status != http.StatusCreated {
		t.Fatalf("create with an acceptance id of 64 characters = %d %v", status, answer)
	}
	conditions := answer["workOrder"].(map[string]any)["acceptance"].([]any)
	if len(conditions) != 1 || conditions[0].(map[string]any)["id"] != acceptance {
		t.Fatalf("the order carries the conditions %v", conditions)
	}

	// The id of a resource is bounded by a wider column.
	resource := idOf(128)
	status, answer = human.do(http.MethodPost, "/api/resources", map[string]any{
		"type": "skill", "id": resource, "content": "the skill",
	})
	if status != http.StatusCreated {
		t.Fatalf("publish with a resource id of 128 characters = %d %v", status, answer)
	}
	if answer["resource"].(map[string]any)["id"] != resource {
		t.Fatalf("the published resource carries the id %v", answer["resource"])
	}
}

// The MCP exit goes through the same handler: a tool call that carries an
// id that does not fit answers with the same 400 and the same body as the
// HTTP exit does.
func TestTheMCPExitRefusesTheSameWay(t *testing.T) {
	router, store := newTestRouter(t)
	human := humanClient(t, router, store, "lead")
	agent := agentClient(t, router, store, "bot")

	status, answer := human.do(http.MethodPost, "/api/work-orders", map[string]any{
		"projectId": "p1", "title": "the order",
		"acceptance": []map[string]any{{"id": "a1", "title": "the condition", "required": true}},
	})
	if status != http.StatusCreated {
		t.Fatalf("create = %d %v", status, answer)
	}
	order := answer["workOrder"].(map[string]any)
	id := order["id"].(string)
	version := order["version"].(float64)
	status, answer = agent.do(http.MethodPost, "/api/work-orders/"+id+"/claim",
		map[string]any{"expectedVersion": version})
	if status != http.StatusOK {
		t.Fatalf("claim = %d %v", status, answer)
	}
	version = answer["version"].(float64)

	// The same request over the HTTP exit.
	body := map[string]any{
		"expectedVersion": version,
		"acceptanceResults": []map[string]any{
			{"acceptanceId": idOf(65), "verdict": "pass"},
		},
	}
	status, overHTTP := agent.do(http.MethodPost, "/api/work-orders/"+id+"/submit", body)
	if status != http.StatusBadRequest {
		t.Fatalf("the HTTP exit = %d %v, want 400", status, overHTTP)
	}

	// And over the MCP exit: the tool call lands on the same handler.
	server := mcpserver.New(mcpserver.LocalInvoker{Handler: router})
	call := map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{
			"name": "submit_work_order",
			"arguments": map[string]any{
				"path": map[string]any{"id": id},
				"body": body,
			},
		},
	}
	raw, err := json.Marshal(call)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(raw))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+agent.token)
	recorder := httptest.NewRecorder()
	server.HTTPHandler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("the MCP answer = %d %s", recorder.Code, recorder.Body.String())
	}
	reply := struct {
		Result struct {
			IsError           bool `json:"isError"`
			StructuredContent struct {
				Status int            `json:"status"`
				Data   map[string]any `json:"data"`
			} `json:"structuredContent"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}{}
	if err := json.Unmarshal(recorder.Body.Bytes(), &reply); err != nil {
		t.Fatalf("the MCP answer is not JSON: %s", recorder.Body.String())
	}
	result := reply.Result
	if !result.IsError {
		t.Errorf("the MCP answer is not an error: %s", recorder.Body.String())
	}
	if result.StructuredContent.Status != http.StatusBadRequest {
		t.Errorf("the MCP answer carries the status %d, want 400", result.StructuredContent.Status)
	}
	if result.StructuredContent.Data["error"] != overHTTP["error"] {
		t.Errorf("the MCP answer carries %v, the HTTP exit carries %v",
			result.StructuredContent.Data["error"], overHTTP["error"])
	}
	if len(result.Content) == 0 || !strings.Contains(result.Content[0].Text, "acceptanceResults[0].acceptanceId") {
		t.Errorf("the MCP text does not name the field: %v", result.Content)
	}
}

// The limit the contract declares reaches the MCP client: the tool schema of
// an operation is read from the contract, so a client sees the same limit the
// platform enforces.
func TestTheMCPToolSchemaCarriesTheLimit(t *testing.T) {
	for _, op := range application.PublicOperations() {
		if op.Name != "submit_work_order" {
			continue
		}
		raw, err := json.Marshal(mcpserver.ToolInputSchema(op))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), `"maxLength":64`) {
			t.Errorf("the tool schema of %s does not carry the limit: %s", op.Name, raw)
		}
		return
	}
	t.Error("the catalog holds no submit_work_order operation")
}
