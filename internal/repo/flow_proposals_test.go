package repo

// The proposal ledger over a real store: the effect path, the cooldown, the
// observation window and both rollback paths (A3 acceptance 2 and 3, at the
// store level).

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"looplite/internal/domain"
	"looplite/internal/workflow"
)

// proposalBase publishes v1 of a template and returns it.
func proposalBase(t *testing.T, store *Store, id string) domain.WorkflowDefinition {
	t.Helper()
	def := domain.WorkflowDefinition{
		ID: id, Name: "候选流程", Description: "a worker and a gate",
		Nodes: []domain.WorkflowNode{
			{
				ID: "work", Name: "实现", Type: "agent", Role: "开发",
				RolePrompt: "实现需求",
				Acceptance: []domain.AcceptanceItem{
					{ID: "w1", Title: "构建通过", Detail: "go build 全绿", Required: true},
				},
				DefaultTarget: "gate",
			},
			{
				ID: "gate", Name: "交付确认", Type: "approval",
				TaskPrompt: "逐条确认",
				Acceptance: []domain.AcceptanceItem{{ID: "g1", Title: "必过项全过", Required: true}},
			},
		},
	}
	published, err := store.PublishFlowTemplate(def, "tester")
	if err != nil {
		t.Fatal(err)
	}
	return published
}

// promptReword is the whitelisted change: the node brief gets a new wording,
// nothing else moves.
func promptReword(base domain.WorkflowDefinition, wording string) domain.WorkflowDefinition {
	next := base
	next.Version = 0
	next.Nodes = append([]domain.WorkflowNode(nil), base.Nodes...)
	next.Nodes[0].RolePrompt = wording
	return next
}

// newProposal records a pending proposal for the template.
func newProposal(t *testing.T, store *Store, base domain.WorkflowDefinition, wording string) domain.TemplateProposal {
	t.Helper()
	next := promptReword(base, wording)
	verdict := domain.RiskVerdict{Level: domain.RiskLow, HitRules: []string{"LOW_PROMPT"}}
	proposal, err := store.PutTemplateProposal(domain.TemplateProposal{
		TemplateID: base.ID, BaseVersion: base.Version,
		Instruction:   "把引导语改温和些",
		NewDefinition: next,
		Risk:          verdict,
		Evaluation:    domain.ProposalEvaluation{Verdict: "pass"},
		Baseline:      store.TemplateBaseline(base.ID),
		Status:        domain.ProposalPending,
		StatusReason:  domain.ReasonRiskHigh, // overwritten by the pipeline later; stored as given
		ProposedBy:    "tester",
	})
	if err != nil {
		t.Fatal(err)
	}
	return proposal
}

// runOneDoneOrder walks one order through the loop on the work node, with an
// optional gate rejection in the middle. The transitions stamp the timeline.
func runOneDoneOrder(t *testing.T, store *Store, templateID string, templateVersion int, number int, rejected bool) string {
	t.Helper()
	order := domain.WorkOrder{
		ID: templateID + "-o" + strconv.Itoa(number), ProjectID: "p1", Number: number,
		Title: "window order", FlowTemplateID: templateID, FlowTemplateVersion: templateVersion,
		FlowNodeID: "work", Status: domain.WorkOrderOpen, Version: 1,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := store.PutWorkOrder(order); err != nil {
		t.Fatal(err)
	}
	_ = templateVersion
	id := order.ID
	claimed, err := store.ClaimWorkOrder(id, "bot", 1)
	if err != nil {
		t.Fatalf("claim on %s: %v", id, err)
	}
	casVersion := claimed.Version
	step := func(action string) {
		t.Helper()
		updated, err := store.TransitionWorkOrder(id, casVersion, action, "bot", "")
		if err != nil {
			t.Fatalf("%s on %s: %v", action, id, err)
		}
		casVersion = updated.Version
	}
	step(workflow.ActionStart)
	step(workflow.ActionSubmit)
	if rejected {
		step(workflow.ActionReject)
		step(workflow.ActionSubmit)
	}
	step(workflow.ActionApprove)
	return id
}

func TestTemplateProposalAutoEffectsAndRollsBackOnDegradation(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	base := proposalBase(t, store, "selfopt")

	proposal := newProposal(t, store, base, "按需求清单准备全部材料")
	now := time.Now().UTC()
	effected, err := store.AutoEffectTemplateProposal(proposal.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if effected.Status != domain.ProposalAutoEffective || effected.ProposedVersion != 2 {
		t.Fatalf("effected proposal = %s v%d, want auto_effective v2", effected.Status, effected.ProposedVersion)
	}
	if current, found := store.FlowTemplate("selfopt"); !found || current.Version != 2 {
		t.Fatalf("current template version = %d (found %v), want 2", current.Version, found)
	}

	// The cooldown is active now: a second auto effect is refused.
	if !store.AutoEffectCooldownActive("selfopt", now) {
		t.Fatal("cooldown must be active right after an auto effect")
	}
	second := newProposal(t, store, base, "另一种温和说法")
	if _, err := store.AutoEffectTemplateProposal(second.ID, now); !errors.Is(err, ErrFrequencyLimit) {
		t.Fatalf("second auto effect = %v, want ErrFrequencyLimit", err)
	}

	// The observation window runs on orders that took the new version. Three
	// of the ten come back from the gate: the return rate rises by thirty
	// points, which degrades.
	for i := 1; i <= 10; i++ {
		runOneDoneOrder(t, store, "selfopt", 2, i, i <= 3)
	}
	closed := store.CloseTemplateProposalObservations(now.Add(time.Minute))
	if len(closed) != 1 {
		t.Fatalf("closed windows = %d, want 1", len(closed))
	}
	rolled := closed[0]
	if rolled.Rollback == nil || rolled.Rollback.ToVersion != 1 {
		t.Fatalf("rollback record = %+v, want a rollback to v1", rolled.Rollback)
	}
	if current, _ := store.FlowTemplate("selfopt"); current.Version != 1 {
		t.Fatalf("current version after rollback = %d, want 1", current.Version)
	}
	// Closing again changes nothing: the window is done.
	if again := store.CloseTemplateProposalObservations(now.Add(2 * time.Minute)); len(again) != 0 {
		t.Fatalf("second close touched %d proposals", len(again))
	}
}

func TestTemplateProposalObservationClosesHealthy(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	base := proposalBase(t, store, "healthy")
	proposal := newProposal(t, store, base, "温和版本")
	now := time.Now().UTC()
	if _, err := store.AutoEffectTemplateProposal(proposal.ID, now); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 10; i++ {
		runOneDoneOrder(t, store, "healthy", 2, i, false)
	}
	closed := store.CloseTemplateProposalObservations(now.Add(time.Minute))
	if len(closed) != 1 {
		t.Fatalf("closed windows = %d, want 1", len(closed))
	}
	if closed[0].Rollback != nil || closed[0].ObservedUntil == nil {
		t.Fatalf("healthy window = rollback %+v observed %+v, want observed only", closed[0].Rollback, closed[0].ObservedUntil)
	}
	if current, _ := store.FlowTemplate("healthy"); current.Version != 2 {
		t.Fatalf("a healthy window must not roll back, current = v%d", current.Version)
	}
}

func TestTemplateProposalHumanPaths(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	base := proposalBase(t, store, "humans")
	now := time.Now().UTC()

	// Adopt publishes and records in one step.
	adopt := newProposal(t, store, base, "人工采纳的措辞")
	decided, err := store.DecideTemplateProposal(adopt.ID, "adopt", "lead", "看着可以", now)
	if err != nil {
		t.Fatal(err)
	}
	if decided.Status != domain.ProposalAdopted || decided.ProposedVersion != 2 || decided.DecidedBy != "lead" {
		t.Fatalf("adopted = %s v%d by %s", decided.Status, decided.ProposedVersion, decided.DecidedBy)
	}
	if current, _ := store.FlowTemplate("humans"); current.Version != 2 {
		t.Fatalf("current = v%d, want 2 after adoption", current.Version)
	}
	// Deciding twice conflicts.
	if _, err := store.DecideTemplateProposal(adopt.ID, "reject", "lead", "", now); !errors.Is(err, ErrProposalConflict) {
		t.Fatalf("second decision = %v, want ErrProposalConflict", err)
	}

	// Reject leaves the template untouched.
	reject := newProposal(t, store, base, "不要的措辞")
	decided, err = store.DecideTemplateProposal(reject.ID, "reject", "lead", "措辞反而绕", now)
	if err != nil || decided.Status != domain.ProposalRejected {
		t.Fatalf("reject = %v %s", err, decided.Status)
	}
	if current, _ := store.FlowTemplate("humans"); current.Version != 2 {
		t.Fatalf("a rejection must not publish, current = v%d", current.Version)
	}

	// The human can roll an adopted proposal back while its version is
	// current.
	rolled, err := store.RollbackTemplateProposal(adopt.ID, "manual:lead", now)
	if err != nil {
		t.Fatal(err)
	}
	if rolled.Rollback == nil || rolled.Rollback.ToVersion != 1 || rolled.Rollback.Reason != "manual:lead" {
		t.Fatalf("manual rollback record = %+v", rolled.Rollback)
	}
	if current, _ := store.FlowTemplate("humans"); current.Version != 1 {
		t.Fatalf("current = v%d, want 1 after the manual rollback", current.Version)
	}
	// Rolling back twice conflicts: the template has moved on.
	if _, err := store.RollbackTemplateProposal(adopt.ID, "manual:lead", now); !errors.Is(err, ErrProposalConflict) {
		t.Fatalf("second rollback = %v, want ErrProposalConflict", err)
	}
}

func TestTemplateProposalWindowWaitsForSamples(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	base := proposalBase(t, store, "waiting")
	proposal := newProposal(t, store, base, "等观察期的措辞")
	now := time.Now().UTC()
	if _, err := store.AutoEffectTemplateProposal(proposal.ID, now); err != nil {
		t.Fatal(err)
	}
	// Three done orders: under the ten-order mark, inside the fourteen days.
	for i := 1; i <= 3; i++ {
		runOneDoneOrder(t, store, "waiting", 2, i, false)
	}
	if closed := store.CloseTemplateProposalObservations(now.Add(time.Minute)); len(closed) != 0 {
		t.Fatalf("window closed early with %d proposals", len(closed))
	}
	// Fourteen days later the window closes on time alone.
	closed := store.CloseTemplateProposalObservations(now.Add(15 * 24 * time.Hour))
	if len(closed) != 1 || closed[0].Rollback != nil {
		t.Fatalf("after the fallback window: %d closed, rollback %+v", len(closed), closed[0].Rollback)
	}
}

// The cooldown counts from the effect time, not the proposal time: a
// proposal parked for eight days before it took effect must still put the
// template into cooldown, and an effect eight days ago must not.
func TestTemplateProposalCooldownCountsFromTheEffectTime(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	base := proposalBase(t, store, "cooled")
	proposal := newProposal(t, store, base, "冷却口径的措辞")
	now := time.Now().UTC()

	// The proposal sat parked for eight days, then took effect now.
	if err := store.DB.Model(&workflowTemplateProposalRow{}).
		Where("id = ?", proposal.ID).
		Update("created_at", now.Add(-8*24*time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	if store.AutoEffectCooldownActive("cooled", now) {
		t.Fatal("a parked proposal must not hold the cooldown before taking effect")
	}
	if _, err := store.AutoEffectTemplateProposal(proposal.ID, now); err != nil {
		t.Fatalf("effect after the long park: %v", err)
	}

	// The effect stamps decided_at: the cooldown is active now, and a
	// racing effect on a second proposal is refused.
	if !store.AutoEffectCooldownActive("cooled", now) {
		t.Fatal("an effect inside the cooldown must hold it")
	}
	stored, _ := store.TemplateProposal(proposal.ID)
	if stored.DecidedAt.IsZero() || !stored.DecidedAt.Equal(now.UTC()) {
		t.Fatalf("decided_at = %v, want the effect time %v", stored.DecidedAt, now.UTC())
	}
	current, _ := store.FlowTemplate("cooled")
	second := newProposal(t, store, current, "再改一次")
	if _, err := store.AutoEffectTemplateProposal(second.ID, now); !errors.Is(err, ErrFrequencyLimit) {
		t.Fatalf("racing effect inside the cooldown: %v, want ErrFrequencyLimit", err)
	}

	// Eight days later the cooldown has expired.
	if store.AutoEffectCooldownActive("cooled", now.Add(8*24*time.Hour)) {
		t.Fatal("the cooldown must expire after seven days")
	}
}
