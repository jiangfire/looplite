package httpapi

// End-to-end tests of the work order and resource routes: the loop an agent
// runs over the API, the human gate, the CAS contract and the authentication
// of both sides.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"looplite/internal/application"
	"looplite/internal/domain"
	"looplite/internal/repo"
	"looplite/internal/workflow"

	"github.com/gin-gonic/gin"
)

// apiClient calls the test router as one identity: a browser session or a
// bearer token.
type apiClient struct {
	t      *testing.T
	router *gin.Engine
	cookie *http.Cookie
	token  string
}

func (cl apiClient) do(method, path string, body any) (int, map[string]any) {
	cl.t.Helper()
	var payload *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			cl.t.Fatal(err)
		}
		payload = bytes.NewReader(raw)
	} else {
		payload = bytes.NewReader(nil)
	}
	request := httptest.NewRequest(method, path, payload)
	request.Header.Set("Content-Type", "application/json")
	if cl.cookie != nil {
		request.AddCookie(cl.cookie)
	}
	if cl.token != "" {
		request.Header.Set("Authorization", "Bearer "+cl.token)
	}
	recorder := httptest.NewRecorder()
	cl.router.ServeHTTP(recorder, request)
	answer := map[string]any{}
	if recorder.Body.Len() > 0 {
		if err := json.Unmarshal(recorder.Body.Bytes(), &answer); err != nil {
			cl.t.Fatalf("%s %s: answer is not JSON: %s", method, path, recorder.Body.String())
		}
	}
	return recorder.Code, answer
}

// humanClient signs the account in and calls with its session cookie.
func humanClient(t *testing.T, router *gin.Engine, store *repo.Store, login string) apiClient {
	t.Helper()
	createAccount(t, store, login, "pw-"+login)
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

// agentClient mints a personal access token for the account directly in the
// store and calls with it.
func agentClient(t *testing.T, router *gin.Engine, store *repo.Store, login string) apiClient {
	t.Helper()
	user := createAccount(t, store, login, "pw-"+login)
	plaintext := "llp_test_" + login
	sum := sha256.Sum256([]byte(plaintext))
	if err := store.PutAPIToken(domain.APIToken{
		ID: "tok-" + login, UserID: user.ID, Name: "test",
		Prefix: plaintext[:12], TokenHash: hex.EncodeToString(sum[:]),
		CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	return apiClient{t: t, router: router, token: plaintext}
}

// seedFlow publishes a resource and a template that needs it, the smallest
// flow with a node-level acceptance condition and a manual gate.
func seedFlow(t *testing.T, store *repo.Store) domain.WorkflowDefinition {
	t.Helper()
	if _, err := store.PublishResource(domain.ResourceVersion{
		Type: domain.ResourceTypeCLIConfig, ID: "go-toolchain",
		Content: map[string]any{"go": "1.23"},
	}, "test"); err != nil {
		t.Fatal(err)
	}
	def := domain.WorkflowDefinition{
		ID: "test-flow", Name: "测试流程", Description: "two nodes and a gate",
		Nodes: []domain.WorkflowNode{
			{
				ID: "work", Name: "实现", Type: workflow.NodeAgent, Role: "开发",
				RolePrompt: "你是开发角色", TaskPrompt: "按需求实现",
				Acceptance: []domain.AcceptanceItem{
					{ID: "w1", Title: "构建通过", Required: true},
					{ID: "w2", Title: "文档已更新"},
				},
				RequiredResources: []domain.ResourceRef{{Type: domain.ResourceTypeCLIConfig, ID: "go-toolchain"}},
				Gates: []domain.VerificationGate{
					{ID: "g1", Name: "构建", Mode: "command", Commands: []string{"go build ./..."}, ExecutionScope: "workspace", Required: true},
				},
				DefaultTarget: "gate",
			},
			{
				ID: "gate", Name: "交付确认", Type: workflow.NodeApproval,
				TaskPrompt: "逐条确认验收条件",
				Acceptance: []domain.AcceptanceItem{{ID: "a1", Title: "全部必过条件通过", Required: true}},
			},
		},
	}
	published, err := store.PublishFlowTemplate(def, "test")
	if err != nil {
		t.Fatal(err)
	}
	return published
}

// seedProject opens a project in the registry (A5): a new work order can
// only reference a project that exists.
func seedProject(t *testing.T, store *repo.Store, id string) {
	t.Helper()
	if err := store.PutProject(domain.Project{ID: id, Name: "Project " + id}); err != nil {
		t.Fatal(err)
	}
}

func TestAgentLoopOverHTTP(t *testing.T) {
	router, store := newTestRouter(t)
	human := humanClient(t, router, store, "lead")
	seedProject(t, store, "p1")
	agent := agentClient(t, router, store, "bot")
	other := agentClient(t, router, store, "other-bot")
	template := seedFlow(t, store)

	// The human opens a work order on the template.
	status, answer := human.do(http.MethodPost, "/api/work-orders", map[string]any{
		"projectId": "p1", "title": "实现导出", "requirement": "把工单导出成 CSV",
		"flowTemplateId": template.ID,
	})
	if status != http.StatusCreated {
		t.Fatalf("create = %d %v", status, answer)
	}
	order := answer["workOrder"].(map[string]any)
	id := order["id"].(string)
	if order["status"] != domain.WorkOrderOpen || order["flowTemplateVersion"].(float64) != 1 {
		t.Fatalf("created order = %v", order)
	}
	// The acceptance conditions are the union of the nodes' conditions.
	acceptance := order["acceptance"].([]any)
	if len(acceptance) != 3 {
		t.Fatalf("acceptance = %v, want the 3 conditions of the template", acceptance)
	}

	// The agent sees it on the board.
	status, answer = agent.do(http.MethodGet, "/api/work-orders?status=open", nil)
	if status != http.StatusOK || answer["total"].(float64) != 1 {
		t.Fatalf("list = %d %v", status, answer)
	}

	// The agent claims it: the answer carries the node snapshot and the
	// locked resources.
	status, answer = agent.do(http.MethodPost, "/api/work-orders/"+id+"/claim", map[string]any{"expectedVersion": 1})
	if status != http.StatusOK {
		t.Fatalf("claim = %d %v", status, answer)
	}
	claimed := answer["workOrder"].(map[string]any)
	snapshot, ok := claimed["nodeSnapshot"].(map[string]any)
	if !ok {
		t.Fatalf("claim returned no node snapshot: %v", claimed)
	}
	if snapshot["nodeId"] != "work" || snapshot["rolePrompt"] != "你是开发角色" {
		t.Fatalf("snapshot = %v", snapshot)
	}
	snapshotAcceptance := snapshot["acceptance"].([]any)
	if len(snapshotAcceptance) != 2 {
		t.Fatalf("snapshot acceptance = %v, want the entry node's 2 conditions", snapshotAcceptance)
	}
	first := snapshotAcceptance[0].(map[string]any)
	if first["id"] != "w1" || first["title"] != "构建通过" || first["required"] != true {
		t.Fatalf("snapshot acceptance[0] = %v, want the template's w1", first)
	}
	resources := claimed["resources"].([]any)
	if len(resources) != 1 || resources[0].(map[string]any)["version"].(float64) != 1 {
		t.Fatalf("locked resources = %v", resources)
	}
	if len(snapshot["remainingGates"].([]any)) != 1 {
		t.Fatalf("remaining gates = %v", snapshot["remainingGates"])
	}

	// A second agent loses the race.
	status, answer = other.do(http.MethodPost, "/api/work-orders/"+id+"/claim", map[string]any{"expectedVersion": 1})
	if status != http.StatusConflict {
		t.Fatalf("second claim = %d %v, want 409", status, answer)
	}

	version := int64(2)
	act := func(body map[string]any, wantStatus string) map[string]any {
		t.Helper()
		body["expectedVersion"] = version
		status, answer := agent.do(http.MethodPatch, "/api/work-orders/"+id, body)
		if status != http.StatusOK {
			t.Fatalf("action %v = %d %v", body["action"], status, answer)
		}
		version++
		if answer["workOrder"] != nil {
			moved := answer["workOrder"].(map[string]any)
			if wantStatus != "" && moved["status"] != wantStatus {
				t.Fatalf("after %v status = %v, want %s", body["action"], moved["status"], wantStatus)
			}
			return moved
		}
		return answer
	}

	act(map[string]any{"action": "start"}, domain.WorkOrderInProgress)
	act(map[string]any{"action": "progress", "body": "导出逻辑写了一半"}, domain.WorkOrderInProgress)

	// The agent asks a question and mentions the human in the body; the
	// server parses @logins itself (A-MENTIONS) — a client never declares
	// who is mentioned.
	act(map[string]any{"action": "comment", "comment": "CSV 要含已取消的单吗? @lead"}, "")
	version-- // a comment does not move the order

	// The human sees the mention on the board (pull-based notification).
	status, answer = human.do(http.MethodGet, "/api/work-orders?mentionsMe=1", nil)
	if status != http.StatusOK || answer["total"].(float64) != 1 {
		t.Fatalf("mentionsMe list = %d %v", status, answer)
	}
	if answer["orders"].([]any)[0].(map[string]any)["mentionsMe"] != true {
		t.Fatalf("mentionsMe flag = %v", answer["orders"])
	}

	// Submitting without judging a required condition is refused.
	status, answer = agent.do(http.MethodPost, "/api/work-orders/"+id+"/submit", map[string]any{
		"expectedVersion":   version,
		"acceptanceResults": []map[string]any{{"acceptanceId": "w1", "verdict": "pass"}},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("submit without a required verdict = %d %v", status, answer)
	}

	// The agent files its self-evaluation and submits.
	submit := func() {
		t.Helper()
		status, answer := agent.do(http.MethodPost, "/api/work-orders/"+id+"/submit", map[string]any{
			"expectedVersion": version,
			"acceptanceResults": []map[string]any{
				{"acceptanceId": "w1", "verdict": "pass", "note": "go build ./... 通过"},
				{"acceptanceId": "w2", "verdict": "pass"},
				{"acceptanceId": "a1", "verdict": "pass"},
			},
		})
		if status != http.StatusOK {
			t.Fatalf("submit = %d %v", status, answer)
		}
		version++
	}
	submit()

	// The manual gate answers to humans only.
	status, answer = agent.do(http.MethodPost, "/api/work-orders/"+id+"/review", map[string]any{
		"expectedVersion": version, "decision": "approve",
	})
	if status != http.StatusForbidden {
		t.Fatalf("agent review = %d %v, want 403", status, answer)
	}

	// The human rejects: the opinion lands in the discussion thread.
	status, answer = human.do(http.MethodPost, "/api/work-orders/"+id+"/review", map[string]any{
		"expectedVersion": version, "decision": "reject", "note": "导出缺了验收条件列",
		"acceptanceResults": []map[string]any{{"acceptanceId": "w1", "verdict": "fail", "note": "列不全"}},
	})
	if status != http.StatusOK {
		t.Fatalf("reject = %d %v", status, answer)
	}
	version++
	if answer["workOrder"].(map[string]any)["status"] != domain.WorkOrderInProgress {
		t.Fatalf("after reject = %v", answer["workOrder"])
	}

	// The agent reads the rejection and the timeline.
	status, answer = agent.do(http.MethodGet, "/api/work-orders/"+id, nil)
	if status != http.StatusOK {
		t.Fatalf("get = %d %v", status, answer)
	}
	comments := answer["comments"].([]any)
	lastComment := comments[len(comments)-1].(map[string]any)
	if lastComment["body"] != "导出缺了验收条件列" || lastComment["authorKind"] != domain.CommentAuthorHuman {
		t.Fatalf("comments = %v", comments)
	}
	var eventTypes []string
	for _, raw := range answer["events"].([]any) {
		eventTypes = append(eventTypes, raw.(map[string]any)["type"].(string))
	}
	want := []string{"claim", "start", "progress", "submit", "reject"}
	if fmt.Sprint(eventTypes) != fmt.Sprint(want) {
		t.Fatalf("events = %v, want %v", eventTypes, want)
	}
	// Both judges' verdicts are on record.
	results := answer["acceptanceResults"].([]any)
	if len(results) != 4 { // agent filed 3, human filed 1
		t.Fatalf("acceptance results = %v", results)
	}

	// The agent fixes, resubmits, and the human approves.
	act(map[string]any{"action": "output", "outputs": []map[string]any{
		{"kind": "pr", "title": "导出实现", "url": "https://example.test/pr/9"},
	}}, domain.WorkOrderInProgress)
	submit()
	status, answer = human.do(http.MethodPost, "/api/work-orders/"+id+"/review", map[string]any{
		"expectedVersion": version, "decision": "approve", "note": "可以了",
		"acceptanceResults": []map[string]any{
			{"acceptanceId": "w1", "verdict": "pass"},
			{"acceptanceId": "a1", "verdict": "pass"},
		},
	})
	if status != http.StatusOK {
		t.Fatalf("approve = %d %v", status, answer)
	}
	done := answer["workOrder"].(map[string]any)
	if done["status"] != domain.WorkOrderDone {
		t.Fatalf("final = %v", done)
	}
	review := done["review"].(map[string]any)
	if review["decision"] != "approved" || review["reviewer"] != "lead" {
		t.Fatalf("review = %v", review)
	}

	// A final state takes no further write-back.
	status, answer = agent.do(http.MethodPatch, "/api/work-orders/"+id, map[string]any{
		"expectedVersion": version + 1, "action": "progress", "body": "late",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("progress on done = %d %v, want 400", status, answer)
	}
}

func TestWorkOrderRoutesRequireAnIdentity(t *testing.T) {
	router, _ := newTestRouter(t)
	anonymous := apiClient{t: t, router: router}
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/work-orders"},
		{http.MethodPost, "/api/work-orders"},
		{http.MethodGet, "/api/work-orders/wo-1"},
		{http.MethodGet, "/api/resources"},
	} {
		status, _ := anonymous.do(route.method, route.path, nil)
		if status != http.StatusUnauthorized {
			t.Fatalf("%s %s = %d, want 401", route.method, route.path, status)
		}
	}
	badToken := apiClient{t: t, router: router, token: "llp_forged"}
	if status, _ := badToken.do(http.MethodGet, "/api/work-orders", nil); status != http.StatusUnauthorized {
		t.Fatalf("forged token = %d, want 401", status)
	}
}

func TestHumanOnlyRoutesRefuseTokens(t *testing.T) {
	router, store := newTestRouter(t)
	agent := agentClient(t, router, store, "bot")

	status, _ := agent.do(http.MethodPost, "/api/resources", map[string]any{
		"type": "cli_config", "id": "x", "content": map[string]any{},
	})
	if status != http.StatusForbidden {
		t.Fatalf("agent publish = %d, want 403", status)
	}
	status, _ = agent.do(http.MethodPost, "/api/auth/tokens", map[string]any{"name": "self"})
	if status != http.StatusForbidden {
		t.Fatalf("agent mint = %d, want 403", status)
	}
	// A human edit of the requirement side is refused for a token as well.
	human := humanClient(t, router, store, "lead")
	seedProject(t, store, "p1")
	_, answer := human.do(http.MethodPost, "/api/work-orders", map[string]any{
		"projectId": "p1", "title": "t",
	})
	id := answer["workOrder"].(map[string]any)["id"].(string)
	status, _ = agent.do(http.MethodPatch, "/api/work-orders/"+id, map[string]any{
		"expectedVersion": 1, "title": "劫持标题",
	})
	if status != http.StatusForbidden {
		t.Fatalf("agent edit = %d, want 403", status)
	}
}

func TestResourcesOverHTTP(t *testing.T) {
	router, store := newTestRouter(t)
	human := humanClient(t, router, store, "lead")
	agent := agentClient(t, router, store, "bot")

	// Publish two versions of a CLI configuration.
	status, answer := human.do(http.MethodPost, "/api/resources", map[string]any{
		"type": "cli_config", "id": "go-toolchain", "content": map[string]any{"go": "1.23"},
	})
	if status != http.StatusCreated {
		t.Fatalf("publish = %d %v", status, answer)
	}
	human.do(http.MethodPost, "/api/resources", map[string]any{
		"type": "cli_config", "id": "go-toolchain", "content": map[string]any{"go": "1.24"},
	})

	// The agent reads the catalog: the current version by default.
	status, answer = agent.do(http.MethodGet, "/api/resources?type=cli_config", nil)
	if status != http.StatusOK || answer["total"].(float64) != 1 {
		t.Fatalf("catalog = %d %v", status, answer)
	}
	current := answer["resources"].([]any)[0].(map[string]any)
	if current["version"].(float64) != 2 || current["current"] != true {
		t.Fatalf("current = %v", current)
	}

	// The pinned version is still readable.
	status, answer = agent.do(http.MethodGet, "/api/resources/cli_config/go-toolchain?version=1", nil)
	if status != http.StatusOK {
		t.Fatalf("pinned read = %d %v", status, answer)
	}
	pinned := answer["resources"].([]any)[0].(map[string]any)
	if pinned["content"].(map[string]any)["go"] != "1.23" {
		t.Fatalf("pinned = %v", pinned)
	}

	// An MCP server definition with a url is probed at publish.
	mcp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var call struct {
			ID     int64  `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&call)
		w.Header().Set("Content-Type", "application/json")
		switch call.Method {
		case "initialize":
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"protocolVersion":"2025-06-18"}}`, call.ID)
		case "notifications/initialized":
			fmt.Fprint(w, `{}`)
		case "tools/list":
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"tools":[{"name":"read"},{"name":"write"}]}}`, call.ID)
		}
	}))
	defer mcp.Close()
	status, answer = human.do(http.MethodPost, "/api/resources", map[string]any{
		"type": "mcp_server", "id": "docs", "content": map[string]any{"url": mcp.URL},
	})
	if status != http.StatusCreated {
		t.Fatalf("publish mcp = %d %v", status, answer)
	}
	resource := answer["resource"].(map[string]any)
	probe, ok := resource["probeResult"].(map[string]any)
	if !ok {
		t.Fatalf("no probe result: %v", resource)
	}
	if probe["ok"] != true || probe["toolCount"].(float64) != 2 {
		t.Fatalf("probe = %v", probe)
	}
}

func TestTokenMintUseRevoke(t *testing.T) {
	router, store := newTestRouter(t)
	human := humanClient(t, router, store, "lead")

	status, answer := human.do(http.MethodPost, "/api/auth/tokens", map[string]any{"name": "ci"})
	if status != http.StatusCreated {
		t.Fatalf("mint = %d %v", status, answer)
	}
	plaintext := answer["plaintext"].(string)
	tokenID := answer["token"].(map[string]any)["id"].(string)

	holder := apiClient{t: t, router: router, token: plaintext}
	if status, _ := holder.do(http.MethodGet, "/api/work-orders", nil); status != http.StatusOK {
		t.Fatalf("minted token refused: %d", status)
	}

	if status, _ := human.do(http.MethodDelete, "/api/auth/tokens/"+tokenID, nil); status != http.StatusOK {
		t.Fatalf("revoke = %d", status)
	}
	if status, _ := holder.do(http.MethodGet, "/api/work-orders", nil); status != http.StatusUnauthorized {
		t.Fatalf("revoked token accepted: %d", status)
	}
}

// The operation catalog and the router must agree: every published operation
// is a mounted route.
func TestOperationCatalogRoutesAreMounted(t *testing.T) {
	router, _ := newTestRouter(t)
	mounted := map[string]bool{}
	for _, route := range router.Routes() {
		mounted[route.Method+" "+route.Path] = true
	}
	for _, op := range application.PublicOperations() {
		path := op.Path
		for {
			start := bytes.IndexByte([]byte(path), '{')
			if start < 0 {
				break
			}
			end := bytes.IndexByte([]byte(path)[start:], '}')
			name := path[start+1 : start+end]
			path = path[:start] + ":" + name + path[start+end+1:]
		}
		if !mounted[op.Method+" "+path] {
			t.Fatalf("operation %q (%s %s) is not mounted", op.Name, op.Method, op.Path)
		}
	}
}
