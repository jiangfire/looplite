package httpapi

// The self-optimization loop over HTTP (A3): propose → grade → effect or
// park → decide → rollback, against a fake chat-completion endpoint. The
// store-level windows (observation, auto-rollback) run in internal/repo; the
// API walks here prove the wiring: who may ask, what takes effect on its
// own, what waits for a human, and that a new order binds the new version.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"looplite/internal/domain"
	"looplite/internal/llm"
	"looplite/internal/repo"
	"looplite/internal/workflow"
)

// fakeCompletionClient builds a configured LLM client over an endpoint that
// answers every completion with one canned text.
func fakeCompletionClient(t *testing.T, answer string) *llm.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": answer}}},
		})
		_, _ = w.Write(raw)
	}))
	t.Cleanup(server.Close)
	t.Setenv(llm.EnvBaseURL, server.URL)
	t.Setenv(llm.EnvModel, "test-model")
	client, err := llm.FromEnv(nil)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// walkTwentyDone runs twenty orders of one template version through the
// whole loop, so the sample threshold clears for the proposal pipeline.
func walkTwentyDone(t *testing.T, store *repo.Store, templateID string, templateVersion int) {
	t.Helper()
	now := time.Now().UTC()
	for i := 1; i <= 20; i++ {
		order := domain.WorkOrder{
			ID: fmt.Sprintf("%s-h%d", templateID, i), ProjectID: "p1", Number: 100 + i,
			Title: "history", FlowTemplateID: templateID, FlowTemplateVersion: templateVersion,
			FlowNodeID: "work", Status: domain.WorkOrderOpen, Version: 1,
			CreatedAt: now, UpdatedAt: now,
		}
		if err := store.PutWorkOrder(order); err != nil {
			t.Fatal(err)
		}
		claimed, err := store.ClaimWorkOrder(order.ID, "bot", 1)
		if err != nil {
			t.Fatal(err)
		}
		step := func(action string) domain.WorkOrder {
			t.Helper()
			updated, err := store.TransitionWorkOrder(order.ID, claimed.Version, action, "bot", "")
			if err != nil {
				t.Fatalf("%s on %s: %v", action, order.ID, err)
			}
			claimed = updated
			return updated
		}
		step(workflow.ActionStart)
		step(workflow.ActionSubmit)
		step(workflow.ActionApprove)
	}
}

// createOrderOnTemplate posts one order bound to the template and returns
// its id.
func createOrderOnTemplate(t *testing.T, client apiClient, templateID string) string {
	t.Helper()
	status, answer := client.do(http.MethodPost, "/api/work-orders", map[string]any{
		"projectId": "p1", "title": "领新版本", "flowTemplateId": templateID,
	})
	if status != http.StatusCreated {
		t.Fatalf("create order: %d %s", status, answer)
	}
	order := answer["workOrder"].(map[string]any)
	id, _ := order["id"].(string)
	if id == "" {
		t.Fatalf("created order has no id: %s", order)
	}
	return id
}

func TestProposalPipelineOverHTTP(t *testing.T) {
	router, store := newTestRouter(t)
	published := seedFlow(t, store)
	human := humanClient(t, router, store, "lead")

	// The router was built with an unconfigured client: proposal creation is
	// refused with a clear error.
	status, answer := human.do(http.MethodPost, "/api/workflow-template-proposals",
		map[string]any{"templateId": "test-flow", "instruction": "换个说法"})
	if status != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured llm: %d %s", status, answer)
	}

	// The token side is refused everywhere on this surface.
	agent := agentClient(t, router, store, "bot")
	status, _ = agent.do(http.MethodPost, "/api/workflow-template-proposals",
		map[string]any{"templateId": "test-flow", "instruction": "换个说法"})
	if status != http.StatusForbidden {
		t.Fatalf("agent proposal creation: %d, want 403", status)
	}

	// A router whose LLM drafts the whitelisted wording change.
	current, _ := store.FlowTemplate("test-flow")
	reworded := current
	reworded.Nodes = append([]domain.WorkflowNode(nil), current.Nodes...)
	reworded.Nodes[0].RolePrompt = "按需求清单准备，完成后自跑构建"
	draft, _ := json.Marshal(reworded)
	proposalRouter := New(store, nil, fakeCompletionClient(t, string(draft)))
	proposer := humanClient(t, proposalRouter, store, "lead")

	// A fresh template has no history: the sample gate parks the proposal.
	status, answer = proposer.do(http.MethodPost, "/api/workflow-template-proposals",
		map[string]any{"templateId": "test-flow", "instruction": "把引导语改温和些"})
	if status != http.StatusCreated {
		t.Fatalf("create proposal: %d %s", status, answer)
	}
	proposal := answer["proposal"].(map[string]any)
	if proposal["status"] != domain.ProposalPending {
		t.Fatalf("fresh template proposal = %s, want pending", proposal["status"])
	}
	if proposal["statusReason"] != domain.ReasonSampleInsufficent {
		t.Fatalf("status reason = %v, want sample_insufficient", proposal["statusReason"])
	}
	verdict := proposal["risk"].(map[string]any)
	if verdict["level"] != string(domain.RiskLow) {
		t.Fatalf("risk level = %v, want low", verdict["level"])
	}

	// Give the template its history, then the same change takes effect on
	// its own.
	walkTwentyDone(t, store, "test-flow", published.Version)
	status, answer = proposer.do(http.MethodPost, "/api/workflow-template-proposals",
		map[string]any{"templateId": "test-flow", "instruction": "把引导语改温和些"})
	if status != http.StatusCreated {
		t.Fatalf("create proposal with history: %d %s", status, answer)
	}
	proposal = answer["proposal"].(map[string]any)
	if proposal["status"] != domain.ProposalAutoEffective {
		t.Fatalf("proposal = %v (%v), want auto_effective", proposal["status"], proposal["statusReason"])
	}
	if version, _ := proposal["proposedVersion"].(float64); int(version) != published.Version+1 {
		t.Fatalf("proposedVersion = %v, want %d", version, published.Version+1)
	}
	if current, _ := store.FlowTemplate("test-flow"); current.Version != published.Version+1 {
		t.Fatalf("current template version = %d, want %d", current.Version, published.Version+1)
	}

	// A new order binds the new version (D26): the loop closed.
	orderID := createOrderOnTemplate(t, proposer, "test-flow")
	agentBot := agentClient(t, proposalRouter, store, "bot2")
	status, answer = agentBot.do(http.MethodPost, "/api/work-orders/"+orderID+"/claim", map[string]any{"expectedVersion": 1})
	if status != http.StatusOK {
		t.Fatalf("claim on the new version: %d %s", status, answer)
	}
	if version, _ := answer["workOrder"].(map[string]any)["flowTemplateVersion"].(float64); int(version) != published.Version+1 {
		t.Fatalf("claimed order locked template version %v, want %d", version, published.Version+1)
	}

	// A second ask during the cooldown cannot take effect on its own: the
	// hard frequency limit parks it, and the human may still decline it.
	status, answer = proposer.do(http.MethodPost, "/api/workflow-template-proposals",
		map[string]any{"templateId": "test-flow", "instruction": "再改一次"})
	if status != http.StatusCreated {
		t.Fatalf("create proposal in cooldown: %d %s", status, answer)
	}
	parked := answer["proposal"].(map[string]any)
	if parked["status"] != domain.ProposalPending || parked["statusReason"] != domain.ReasonFrequencyLimit {
		t.Fatalf("cooldown proposal = %v/%v, want pending/frequency_limit", parked["status"], parked["statusReason"])
	}
	parkedID, _ := parked["id"].(string)
	status, answer = proposer.do(http.MethodPut, "/api/workflow-template-proposals/"+parkedID,
		map[string]any{"decision": "reject", "note": "七天一次"})
	if status != http.StatusOK || answer["proposal"].(map[string]any)["status"] != domain.ProposalRejected {
		t.Fatalf("decline the parked proposal: %d %s", status, answer)
	}

	// The ledger answers, newest first, and the single read matches.
	status, answer = proposer.do(http.MethodGet, "/api/workflow-template-proposals?templateId=test-flow", nil)
	if status != http.StatusOK {
		t.Fatalf("list proposals: %d", status)
	}
	proposals := answer["proposals"].([]any)
	if len(proposals) != 3 {
		t.Fatalf("ledger has %d proposals, want 3", len(proposals))
	}
	var id string
	for _, row := range proposals {
		entry := row.(map[string]any)
		if entry["status"] == domain.ProposalAutoEffective {
			id, _ = entry["id"].(string)
		}
	}
	if id == "" {
		t.Fatalf("no auto-effective proposal in the ledger: %v", proposals)
	}
	status, answer = proposer.do(http.MethodGet, "/api/workflow-template-proposals/"+id, nil)
	if status != http.StatusOK || answer["proposal"].(map[string]any)["id"] != id {
		t.Fatalf("read one proposal: %d %s", status, answer)
	}

	// Deciding an auto-effective proposal conflicts.
	status, _ = proposer.do(http.MethodPut, "/api/workflow-template-proposals/"+id,
		map[string]any{"decision": "reject", "note": "晚了"})
	if status != http.StatusConflict {
		t.Fatalf("decide an auto-effective proposal: %d, want 409", status)
	}

	// The human can roll the effective proposal back while its version is
	// current.
	status, answer = proposer.do(http.MethodPost, "/api/workflow-template-proposals/"+id+"/rollback", nil)
	if status != http.StatusOK {
		t.Fatalf("rollback: %d %s", status, answer)
	}
	rolled := answer["proposal"].(map[string]any)
	if rolled["rollback"] == nil {
		t.Fatalf("rollback record missing on %s", rolled)
	}
	if current, _ := store.FlowTemplate("test-flow"); current.Version != published.Version {
		t.Fatalf("current version after rollback = %d, want %d", current.Version, published.Version)
	}
}

func TestHighRiskProposalWaitsForTheHuman(t *testing.T) {
	_, store := newTestRouter(t)
	published := seedFlow(t, store)

	// The fake LLM adds an acceptance condition: judged high risk, and the
	// offline evaluation flags the growth.
	heavier := published
	heavier.Nodes = append([]domain.WorkflowNode(nil), published.Nodes...)
	heavier.Nodes[0].Acceptance = append(append([]domain.AcceptanceItem(nil), published.Nodes[0].Acceptance...),
		domain.AcceptanceItem{ID: "w9", Title: "压测通过", Required: true})
	draft, _ := json.Marshal(heavier)
	proposalRouter := New(store, nil, fakeCompletionClient(t, string(draft)))
	human := humanClient(t, proposalRouter, store, "lead")

	walkTwentyDone(t, store, "test-flow", published.Version)
	status, answer := human.do(http.MethodPost, "/api/workflow-template-proposals",
		map[string]any{"templateId": "test-flow", "instruction": "加一条压测条件"})
	if status != http.StatusCreated {
		t.Fatalf("create: %d %s", status, answer)
	}
	proposal := answer["proposal"].(map[string]any)
	if proposal["status"] != domain.ProposalPending || proposal["statusReason"] != domain.ReasonRiskHigh {
		t.Fatalf("high-risk proposal = %v/%v, want pending/risk_high", proposal["status"], proposal["statusReason"])
	}
	verdict := proposal["risk"].(map[string]any)
	if verdict["level"] != string(domain.RiskHigh) {
		t.Fatalf("risk level = %v, want high", verdict["level"])
	}
	if current, _ := store.FlowTemplate("test-flow"); current.Version != published.Version {
		t.Fatalf("a pending proposal must not publish, current = v%d", current.Version)
	}

	// Adopt publishes and records the human verdict.
	id, _ := proposal["id"].(string)
	status, answer = human.do(http.MethodPut, "/api/workflow-template-proposals/"+id,
		map[string]any{"decision": "adopt", "note": "压测有必要"})
	if status != http.StatusOK {
		t.Fatalf("adopt: %d %s", status, answer)
	}
	decided := answer["proposal"].(map[string]any)
	if decided["status"] != domain.ProposalAdopted || decided["decidedBy"] != "lead" || decided["decisionNote"] != "压测有必要" {
		t.Fatalf("adopted proposal = %s by %s (%v)", decided["status"], decided["decidedBy"], decided["decisionNote"])
	}
	if current, _ := store.FlowTemplate("test-flow"); current.Version != published.Version+1 {
		t.Fatalf("current = v%d, want %d after adoption", current.Version, published.Version+1)
	}
}

func TestProposalRollbackRefusesWhenTheTemplateMovedOn(t *testing.T) {
	_, store := newTestRouter(t)
	published := seedFlow(t, store)

	reworded := published
	reworded.Nodes = append([]domain.WorkflowNode(nil), published.Nodes...)
	reworded.Nodes[0].RolePrompt = "第二版的措辞"
	draft, _ := json.Marshal(reworded)
	proposalRouter := New(store, nil, fakeCompletionClient(t, string(draft)))
	proposer := humanClient(t, proposalRouter, store, "lead")

	proposal, err := store.PutTemplateProposal(domain.TemplateProposal{
		TemplateID: "test-flow", BaseVersion: published.Version,
		Instruction: "措辞", NewDefinition: reworded,
		Risk:       domain.RiskVerdict{Level: domain.RiskLow, HitRules: []string{"LOW_PROMPT"}},
		Evaluation: domain.ProposalEvaluation{Verdict: "pass"},
		Status:     domain.ProposalPending, ProposedBy: "lead",
	})
	if err != nil {
		t.Fatal(err)
	}
	status, answer := proposer.do(http.MethodPut, "/api/workflow-template-proposals/"+proposal.ID,
		map[string]any{"decision": "adopt", "note": ""})
	if status != http.StatusOK {
		t.Fatalf("adopt: %d %s", status, answer)
	}
	// The adoption publishes the proposal's version; a hand publish then
	// moves the template past it, and rolling the old proposal back is
	// refused — only the current version's own proposal may roll back.
	if _, err := store.PublishFlowTemplate(published, "lead"); err != nil {
		t.Fatal(err)
	}
	status, _ = proposer.do(http.MethodPost, "/api/workflow-template-proposals/"+proposal.ID+"/rollback", nil)
	if status != http.StatusConflict {
		t.Fatalf("rollback of a superseded proposal: %d, want 409", status)
	}
}
