package httpapi

// The self-optimization chain on a real database (A-LLM): a model proposes,
// the rule engine grades, the hard constraints gate, a human decides, the
// template publishes — over real HTTP on the database the environment names,
// with the llmtest double as the endpoint. What this proves is the pipeline:
// that a real completion travels from the endpoint through the real client
// into a draft, a verdict, a ledger record and a published version. What it
// does not prove is anything about a real model — the summary says so.
//
// The observation window of A3 closes on the scheduler's tick in the running
// service; here the test calls the same store method the tick calls
// (CloseTemplateProposalObservations) on the same store the service uses.

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"looplite/internal/domain"
	"looplite/internal/repo"
	"looplite/internal/workflow"
)

// selfoptWalkOrder walks one order of the template through the whole loop
// over HTTP: create, claim, start, submit, review — with an optional trip
// back from the gate in the middle, which is what degrades the observation
// window.
func selfoptWalkOrder(t *testing.T, browser, agent *http.Client, bearer map[string]string, server, templateID string, rejectOnce bool) {
	t.Helper()
	status, answer := chainRequest(t, browser, http.MethodPost, server+"/api/work-orders", nil,
		map[string]any{"projectId": "selfopt", "title": "样本单", "flowTemplateId": templateID})
	chainExpect(t, status, answer, http.StatusCreated, "open a sample order")
	id, version := chainOrder(t, answer)

	status, answer = chainRequest(t, agent, http.MethodPost, server+"/api/work-orders/"+id+"/claim",
		bearer, map[string]any{"expectedVersion": version})
	chainExpect(t, status, answer, http.StatusOK, "claim the sample order")
	_, version = chainOrder(t, answer)

	status, answer = chainRequest(t, agent, http.MethodPatch, server+"/api/work-orders/"+id,
		bearer, map[string]any{"expectedVersion": version, "action": "start", "body": "开工"})
	chainExpect(t, status, answer, http.StatusOK, "start the sample order")
	_, version = chainOrder(t, answer)

	submit := func() {
		status, answer := chainRequest(t, agent, http.MethodPost, server+"/api/work-orders/"+id+"/submit",
			bearer, map[string]any{
				"expectedVersion": version,
				"acceptanceResults": []map[string]any{
					{"acceptanceId": "w1", "verdict": "pass", "note": "构建绿"},
					{"acceptanceId": "a1", "verdict": "pass", "note": "自检过"},
				},
			})
		chainExpect(t, status, answer, http.StatusOK, "submit the sample order")
		_, version = chainOrder(t, answer)
	}
	review := func(decision, note string) {
		status, answer := chainRequest(t, browser, http.MethodPost, server+"/api/work-orders/"+id+"/review",
			nil, map[string]any{"expectedVersion": version, "decision": decision, "note": note})
		chainExpect(t, status, answer, http.StatusOK, "review the sample order")
		_, version = chainOrder(t, answer)
	}

	submit()
	if rejectOnce {
		review("reject", "引导语不清，重做")
		submit()
	}
	review("approve", "")
}

// selfoptFlow publishes the template the chain optimizes. Its id is unique
// per run: the sample gate reads the template's own history, so a reused
// database must not leak one run's history into the next.
func selfoptFlow(t *testing.T, store *repo.Store, id string) domain.WorkflowDefinition {
	t.Helper()
	if _, err := store.PublishResource(domain.ResourceVersion{
		Type: domain.ResourceTypeCLIConfig, ID: "go-toolchain",
		Content: map[string]any{"go": "1.23"},
	}, "selfopt"); err != nil {
		t.Fatal(err)
	}
	def := domain.WorkflowDefinition{
		ID: id, Name: "自优化链路", Description: "a worker and a gate",
		Nodes: []domain.WorkflowNode{
			{
				ID: "work", Name: "实现", Type: workflow.NodeAgent, Role: "开发",
				RolePrompt: "按需求实现", TaskPrompt: "按需求实现",
				Acceptance:        []domain.AcceptanceItem{{ID: "w1", Title: "构建通过", Required: true}},
				RequiredResources: []domain.ResourceRef{{Type: domain.ResourceTypeCLIConfig, ID: "go-toolchain"}},
				DefaultTarget:     "gate",
			},
			{
				ID: "gate", Name: "交付确认", Type: workflow.NodeApproval,
				TaskPrompt: "逐条确认验收条件",
				Acceptance: []domain.AcceptanceItem{{ID: "a1", Title: "全部必过条件通过", Required: true}},
			},
		},
	}
	published, err := store.PublishFlowTemplate(def, "selfopt")
	if err != nil {
		t.Fatal(err)
	}
	return published
}

// propose asks for one proposal over HTTP and returns the record.
func propose(t *testing.T, browser *http.Client, server, templateID, instruction string) map[string]any {
	t.Helper()
	status, answer := chainRequest(t, browser, http.MethodPost, server+"/api/workflow-template-proposals",
		nil, map[string]any{"templateId": templateID, "instruction": instruction})
	chainExpect(t, status, answer, http.StatusCreated, "propose "+instruction)
	return answer["proposal"].(map[string]any)
}

// hitRulesOf reads the rule hits out of a proposal record.
func hitRulesOf(t *testing.T, proposal map[string]any) []string {
	t.Helper()
	risk, _ := proposal["risk"].(map[string]any)
	raw, _ := risk["hitRules"].([]any)
	out := make([]string, 0, len(raw))
	for _, rule := range raw {
		text, _ := rule.(string)
		out = append(out, text)
	}
	return out
}

// TestTheSelfOptimizationChainOnARealDatabase drives the A3 loop end to end:
// the sample gate, the automatic effect, the cooldown, the observation
// window with its degradation rollback, the high-risk gate and the human
// verdict that publishes — each with its own assertion.
func TestTheSelfOptimizationChainOnARealDatabase(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv(envE2EDSN))
	if dsn == "" {
		t.Skipf("%s is not set: the chain runs against a real database only", envE2EDSN)
	}
	store := openChainStore(t, dsn)
	createAccount(t, store, chainLogin, chainPassword)
	if err := store.PutProject(domain.Project{ID: "selfopt", Name: "self-optimization"}); err != nil {
		t.Fatal(err)
	}
	templateID := fmt.Sprintf("selfopt-%d", time.Now().UTC().UnixNano())
	published := selfoptFlow(t, store, templateID)
	base := published.Version

	// The endpoint is the double; the client is the real one. The model of
	// the script rewords the brief when asked for a gentler wording and adds
	// an acceptance condition when asked for a load test — its own wording,
	// its own ids.
	client, llmServer := fakeLLM(t,
		draftRule("gentle", "温和", func(def *domain.WorkflowDefinition) {
			def.Nodes[0].RolePrompt = "请按需求清单逐项准备，完成后先自检一遍构建再提交。"
		}),
		draftRule("load-test", "压测", func(def *domain.WorkflowDefinition) {
			def.Nodes[0].Acceptance = append(def.Nodes[0].Acceptance,
				domain.AcceptanceItem{ID: "llmtest-load-1", Title: "压测通过", Required: true})
		}),
		narrativeRule(),
	)
	server := httptest.NewServer(New(store, nil, client))
	t.Cleanup(server.Close)
	browser := newBrowserClient(t)
	agent := &http.Client{}

	status, answer := chainRequest(t, browser, http.MethodPost, server.URL+"/api/auth/password",
		map[string]string{"Origin": server.URL},
		map[string]any{"login": chainLogin, "password": chainPassword})
	chainExpect(t, status, answer, http.StatusOK, "the human signs in")
	status, answer = chainRequest(t, browser, http.MethodPost, server.URL+"/api/auth/tokens", nil,
		map[string]any{"name": "selfopt"})
	chainExpect(t, status, answer, http.StatusCreated, "the human mints a token")
	token, _ := answer["plaintext"].(string)
	bearer := map[string]string{"Authorization": "Bearer " + token}

	// Constraint one: a template without history never takes effect on its
	// own — the sample gate parks the first proposal.
	first := propose(t, browser, server.URL, templateID, "把引导语改温和些")
	if first["status"] != domain.ProposalPending || first["statusReason"] != domain.ReasonSampleInsufficent {
		t.Fatalf("the first proposal = %v/%v, want pending/sample_insufficient",
			first["status"], first["statusReason"])
	}
	if rules := hitRulesOf(t, first); len(rules) != 1 || rules[0] != workflow.LOW_PROMPT {
		t.Fatalf("the first proposal hit %v, want [%s]", rules, workflow.LOW_PROMPT)
	}
	firstID, _ := first["id"].(string)

	// The template earns its history: twenty orders through the whole loop.
	for i := 0; i < 20; i++ {
		selfoptWalkOrder(t, browser, agent, bearer, server.URL, templateID, false)
	}

	// The same change now takes effect on its own, and the record carries
	// the effect time — the key the cooldown counts from.
	second := propose(t, browser, server.URL, templateID, "把引导语改温和些")
	if second["status"] != domain.ProposalAutoEffective {
		t.Fatalf("the second proposal = %v (%v), want auto_effective",
			second["status"], second["statusReason"])
	}
	if version := int(chainNumber(t, second, "proposedVersion")); version != base+1 {
		t.Fatalf("the second proposal published v%d, want v%d", version, base+1)
	}
	decidedAt, _ := time.Parse(time.RFC3339Nano, chainText(t, second, "decidedAt"))
	if decidedAt.Year() < 2000 {
		t.Fatalf("the automatic effect left decidedAt %q: the cooldown has no key to count from", decidedAt)
	}
	secondID, _ := second["id"].(string)
	if current, _ := store.FlowTemplate(templateID); current.Version != base+1 {
		t.Fatalf("the current template is v%d, want v%d", current.Version, base+1)
	}

	// A new order binds the new version.
	status, answer = chainRequest(t, browser, http.MethodPost, server.URL+"/api/work-orders", nil,
		map[string]any{"projectId": "selfopt", "title": "绑定新版", "flowTemplateId": templateID})
	chainExpect(t, status, answer, http.StatusCreated, "open an order on the new version")
	if version := int(chainNumber(t, answer, "workOrder", "flowTemplateVersion")); version != base+1 {
		t.Fatalf("the new order locked v%d, want v%d", version, base+1)
	}

	// Constraint two: the cooldown — seven days, counted from the effect —
	// parks the next automatic ask, and the human declines it.
	third := propose(t, browser, server.URL, templateID, "把引导语再改温和些")
	if third["status"] != domain.ProposalPending || third["statusReason"] != domain.ReasonFrequencyLimit {
		t.Fatalf("the third proposal = %v/%v, want pending/frequency_limit",
			third["status"], third["statusReason"])
	}
	thirdID, _ := third["id"].(string)
	status, answer = chainRequest(t, browser, http.MethodPut,
		server.URL+"/api/workflow-template-proposals/"+thirdID, nil,
		map[string]any{"decision": "reject", "note": "七天一次"})
	chainExpect(t, status, answer, http.StatusOK, "decline the parked proposal")
	// The first proposal is stale now; the human declines it too.
	status, answer = chainRequest(t, browser, http.MethodPut,
		server.URL+"/api/workflow-template-proposals/"+firstID, nil,
		map[string]any{"decision": "reject", "note": "措辞以生效的那条为准"})
	chainExpect(t, status, answer, http.StatusOK, "decline the stale proposal")

	// Constraint three: the observation window. Ten orders on the new
	// version, three of them come back from the gate — the return rate
	// rises thirty points over the baseline, which degrades.
	for i := 0; i < 10; i++ {
		selfoptWalkOrder(t, browser, agent, bearer, server.URL, templateID, i < 3)
	}
	closed := store.CloseTemplateProposalObservations(time.Now().UTC())
	if len(closed) != 1 {
		t.Fatalf("the close touched %d proposals, want 1", len(closed))
	}
	if current, _ := store.FlowTemplate(templateID); current.Version != base {
		t.Fatalf("the degraded template is still v%d, want rolled back to v%d", current.Version, base)
	}
	status, answer = chainRequest(t, browser, http.MethodGet,
		server.URL+"/api/workflow-template-proposals/"+secondID, nil, nil)
	chainExpect(t, status, answer, http.StatusOK, "read the rolled-back proposal")
	rollback, _ := answer["proposal"].(map[string]any)["rollback"].(map[string]any)
	if rollback == nil {
		t.Fatal("the rolled-back proposal carries no rollback record")
	}
	if to := int(chainNumber(t, rollback, "toVersion")); to != base {
		t.Fatalf("the rollback went to v%d, want v%d", to, base)
	}
	if reason, _ := rollback["reason"].(string); !strings.HasPrefix(reason, "auto:degradation:") {
		t.Fatalf("the rollback reason is %q, want auto:degradation:*", reason)
	}

	// The high-risk gate: the model adds an acceptance condition, the rule
	// engine names the rule, the proposal waits for a human — and the human
	// verdict publishes the new version.
	fourth := propose(t, browser, server.URL, templateID, "加一条压测验收条件")
	if fourth["status"] != domain.ProposalPending || fourth["statusReason"] != domain.ReasonRiskHigh {
		t.Fatalf("the fourth proposal = %v/%v, want pending/risk_high",
			fourth["status"], fourth["statusReason"])
	}
	if rules := hitRulesOf(t, fourth); len(rules) != 1 || rules[0] != workflow.HIGH_ACCEPTANCE {
		t.Fatalf("the fourth proposal hit %v, want [%s]", rules, workflow.HIGH_ACCEPTANCE)
	}
	fourthID, _ := fourth["id"].(string)
	status, answer = chainRequest(t, browser, http.MethodPut,
		server.URL+"/api/workflow-template-proposals/"+fourthID, nil,
		map[string]any{"decision": "adopt", "note": "压测有必要"})
	chainExpect(t, status, answer, http.StatusOK, "adopt the high-risk proposal")
	adopted := answer["proposal"].(map[string]any)
	if adopted["status"] != domain.ProposalAdopted || adopted["decidedBy"] != chainLogin {
		t.Fatalf("the adopted proposal = %v by %v", adopted["status"], adopted["decidedBy"])
	}
	if current, _ := store.FlowTemplate(templateID); current.Version != base+2 {
		t.Fatalf("the adopted template is v%d, want v%d", current.Version, base+2)
	}
	status, answer = chainRequest(t, browser, http.MethodPost, server.URL+"/api/work-orders", nil,
		map[string]any{"projectId": "selfopt", "title": "绑定采纳版", "flowTemplateId": templateID})
	chainExpect(t, status, answer, http.StatusCreated, "open an order on the adopted version")
	if version := int(chainNumber(t, answer, "workOrder", "flowTemplateVersion")); version != base+2 {
		t.Fatalf("the adopted order locked v%d, want v%d", version, base+2)
	}

	// Constraint four: the ledger holds every proposal with its rule hits,
	// and every request the platform made was well formed.
	status, answer = chainRequest(t, browser, http.MethodGet,
		server.URL+"/api/workflow-template-proposals?templateId="+templateID, nil, nil)
	chainExpect(t, status, answer, http.StatusOK, "read the ledger")
	ledger := chainList(t, answer, "proposals")
	if len(ledger) != 4 {
		t.Fatalf("the ledger holds %d proposals, want 4", len(ledger))
	}
	for _, row := range ledger {
		entry := row.(map[string]any)
		if rules := hitRulesOf(t, entry); len(rules) == 0 {
			t.Errorf("the proposal %v carries no rule hits", entry["id"])
		}
	}
	if failures := llmServer.Failures(); len(failures) != 0 {
		t.Fatalf("the endpoint flagged %v", failures)
	}
	// Two completions per proposal: the draft and the narrative.
	if got := len(llmServer.Requests()); got != 8 {
		t.Fatalf("the endpoint saw %d requests, want 8", got)
	}

	// The summary is appended to the one of the business chain. The marker
	// line says the endpoint was the fake — the compare job strips "#" lines
	// before diffing, so the marker travels with the artifact without
	// entering the state comparison. The state lines are dialect-free.
	summary := []string{
		"# llm_endpoint=fake-scripted",
		"llm.requests=8",
		"proposal.sample=" + domain.ProposalPending + "/" + domain.ReasonSampleInsufficent,
		"proposal.auto=" + domain.ProposalAutoEffective,
		"proposal.cooldown=" + domain.ProposalPending + "/" + domain.ReasonFrequencyLimit,
		"proposal.highrisk=" + domain.ProposalPending + "/" + domain.ReasonRiskHigh + "/" + workflow.HIGH_ACCEPTANCE,
		"proposal.adopted=" + domain.ProposalAdopted,
		"observation=auto_rollback",
		"ledger=4",
	}
	text := strings.Join(summary, "\n") + "\n"
	t.Logf("self-optimization summary:\n%s", text)
	if path := strings.TrimSpace(os.Getenv(envE2ESummary)); path != "" {
		file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatalf("open the summary %s: %v", path, err)
		}
		defer file.Close()
		if _, err := file.WriteString(text); err != nil {
			t.Fatalf("append the summary to %s: %v", path, err)
		}
	}
}
