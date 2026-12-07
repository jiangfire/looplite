package repo

// Tests of the collaboration surface of the work order domain: the state
// machine transitions with their CAS guard, the timeline the system writes,
// the discussion thread, the per-condition verdicts and the watchers.

import (
	"errors"
	"testing"

	"looplite/internal/domain"
	"looplite/internal/workflow"
)

// openOrder stores an open work order at version 1.
func openOrder(t *testing.T, store *Store, id string) domain.WorkOrder {
	t.Helper()
	order := domain.WorkOrder{
		ID: id, ProjectID: "p1", Number: 1, Title: "collab test",
		Status: domain.WorkOrderOpen, Version: 1,
		FlowTemplateID: "tpl", FlowTemplateVersion: 2, FlowNodeID: "node-1",
	}
	if err := store.PutWorkOrder(order); err != nil {
		t.Fatal(err)
	}
	return order
}

func TestWorkOrderWalksTheWholeMachine(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	order := openOrder(t, store, "wo-walk")
	version := order.Version

	step := func(action, actor, wantStatus string) {
		t.Helper()
		var err error
		if action == workflow.ActionClaim {
			order, err = store.ClaimWorkOrder(order.ID, actor, version)
		} else {
			order, err = store.TransitionWorkOrder(order.ID, version, action, actor, "detail of "+action)
		}
		if err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		version++
		if order.Status != wantStatus {
			t.Fatalf("after %s status = %q, want %q", action, order.Status, wantStatus)
		}
		if order.Version != version {
			t.Fatalf("after %s version = %d, want %d", action, order.Version, version)
		}
	}

	step(workflow.ActionClaim, "agent-a", domain.WorkOrderClaimed)
	step(workflow.ActionStart, "agent-a", domain.WorkOrderInProgress)
	step(workflow.ActionProgress, "agent-a", domain.WorkOrderInProgress)
	step(workflow.ActionBlock, "agent-a", domain.WorkOrderBlocked)
	step(workflow.ActionUnblock, "agent-a", domain.WorkOrderInProgress)
	step(workflow.ActionSubmit, "agent-a", domain.WorkOrderInReview)
	step(workflow.ActionReject, "reviewer", domain.WorkOrderInProgress)
	step(workflow.ActionSubmit, "agent-a", domain.WorkOrderInReview)
	step(workflow.ActionApprove, "reviewer", domain.WorkOrderDone)

	// Every step landed on the timeline, in order, with its actor and node.
	events := store.WorkOrderEvents(order.ID)
	want := []string{
		workflow.ActionClaim, workflow.ActionStart, workflow.ActionProgress,
		workflow.ActionBlock, workflow.ActionUnblock, workflow.ActionSubmit,
		workflow.ActionReject, workflow.ActionSubmit, workflow.ActionApprove,
	}
	if len(events) != len(want) {
		t.Fatalf("events = %d, want %d: %+v", len(events), len(want), events)
	}
	for i, event := range events {
		if event.Type != want[i] {
			t.Fatalf("event %d = %q, want %q", i, event.Type, want[i])
		}
		if event.NodeID != "node-1" {
			t.Fatalf("event %d has node %q, want node-1", i, event.NodeID)
		}
	}
	if events[1].Actor != "agent-a" || events[6].Actor != "reviewer" {
		t.Fatalf("actors = %q / %q", events[1].Actor, events[6].Actor)
	}
	if events[3].Detail != "detail of block" {
		t.Fatalf("block detail = %q", events[3].Detail)
	}

	// A final state takes no further action.
	if _, err := store.TransitionWorkOrder(order.ID, version, workflow.ActionCancel, "reviewer", ""); !errors.Is(err, workflow.ErrIllegalMove) {
		t.Fatalf("cancel on done = %v, want ErrIllegalMove", err)
	}
}

func TestTransitionRejectsIllegalMoves(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	openOrder(t, store, "wo-illegal")

	for _, action := range []string{
		workflow.ActionStart, workflow.ActionSubmit, workflow.ActionApprove, workflow.ActionUnblock,
	} {
		if _, err := store.TransitionWorkOrder("wo-illegal", 1, action, "agent-a", ""); !errors.Is(err, workflow.ErrIllegalMove) {
			t.Errorf("%s on open = %v, want ErrIllegalMove", action, err)
		}
	}
	// claim goes through ClaimWorkOrder, not through the generic transition.
	if _, err := store.TransitionWorkOrder("wo-illegal", 1, workflow.ActionClaim, "agent-a", ""); !errors.Is(err, workflow.ErrIllegalMove) {
		t.Errorf("claim via TransitionWorkOrder = %v, want ErrIllegalMove", err)
	}
	// A refused move writes no event.
	if events := store.WorkOrderEvents("wo-illegal"); len(events) != 0 {
		t.Fatalf("refused moves wrote events: %+v", events)
	}
	// The order itself did not move.
	order, _ := store.WorkOrder("wo-illegal")
	if order.Status != domain.WorkOrderOpen || order.Version != 1 {
		t.Fatalf("order moved on a refused transition: %+v", order)
	}
}

func TestTransitionConflictOnStaleVersion(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	openOrder(t, store, "wo-stale")
	if _, err := store.ClaimWorkOrder("wo-stale", "agent-a", 1); err != nil {
		t.Fatal(err)
	}
	// The claim moved the version to 2; a transition on the stale version 1
	// loses.
	if _, err := store.TransitionWorkOrder("wo-stale", 1, workflow.ActionStart, "agent-b", ""); !errors.Is(err, ErrWorkOrderConflict) {
		t.Fatalf("stale transition = %v, want ErrWorkOrderConflict", err)
	}
}

func TestReleaseSendsTheOrderBackToThePool(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	openOrder(t, store, "wo-release")
	claimed, err := store.ClaimWorkOrder("wo-release", "agent-a", 1)
	if err != nil {
		t.Fatal(err)
	}
	released, err := store.TransitionWorkOrder(claimed.ID, claimed.Version, workflow.ActionRelease, "agent-a", "cannot take it")
	if err != nil {
		t.Fatal(err)
	}
	if released.Status != domain.WorkOrderOpen || released.ClaimedBy != "" || !released.ClaimedAt.IsZero() {
		t.Fatalf("released order = %+v", released)
	}
	// Back in the pool, another agent can take it.
	if _, err := store.ClaimWorkOrder("wo-release", "agent-b", released.Version); err != nil {
		t.Fatalf("re-claim after release: %v", err)
	}
}

func TestCancelFromAnyNonFinalState(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	openOrder(t, store, "wo-cancel")
	claimed, err := store.ClaimWorkOrder("wo-cancel", "agent-a", 1)
	if err != nil {
		t.Fatal(err)
	}
	started, err := store.TransitionWorkOrder(claimed.ID, claimed.Version, workflow.ActionStart, "agent-a", "")
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := store.TransitionWorkOrder(started.ID, started.Version, workflow.ActionCancel, "reviewer", "no longer needed")
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != domain.WorkOrderCancelled {
		t.Fatalf("status = %q, want cancelled", cancelled.Status)
	}
	if _, err := store.TransitionWorkOrder(cancelled.ID, cancelled.Version, workflow.ActionClaim, "agent-b", ""); !errors.Is(err, workflow.ErrIllegalMove) {
		t.Fatalf("claim on cancelled = %v, want ErrIllegalMove", err)
	}
}

func TestHandoffPassesTheOrderToAnotherHolder(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	openOrder(t, store, "wo-handoff")
	// An open order has no holder, so there is nothing to hand off.
	if _, err := store.HandoffWorkOrder("wo-handoff", "agent-b", "user:lead", 1); !errors.Is(err, workflow.ErrIllegalMove) {
		t.Fatalf("handoff of an open order = %v, want ErrIllegalMove", err)
	}

	claimed, err := store.ClaimWorkOrder("wo-handoff", "agent-a", 1)
	if err != nil {
		t.Fatal(err)
	}
	handed, err := store.HandoffWorkOrder(claimed.ID, "agent-b", "user:lead", claimed.Version)
	if err != nil {
		t.Fatal(err)
	}
	if handed.ClaimedBy != "agent-b" || handed.Status != domain.WorkOrderClaimed {
		t.Fatalf("handed off order = %+v", handed)
	}
	// The version moved, so the old version is stale now.
	if _, err := store.HandoffWorkOrder(claimed.ID, "agent-c", "user:lead", claimed.Version); !errors.Is(err, ErrWorkOrderConflict) {
		t.Fatalf("handoff on a stale version = %v, want ErrWorkOrderConflict", err)
	}

	events := store.WorkOrderEvents(claimed.ID)
	if len(events) != 2 || events[1].Type != domain.WorkOrderEventHandoff {
		t.Fatalf("events = %+v", events)
	}
	if events[1].Actor != "user:lead" || events[1].Detail != "agent-a -> agent-b" {
		t.Fatalf("handoff event = %+v", events[1])
	}
}

func TestCommentsKeepTheThread(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	openOrder(t, store, "wo-comments")

	if _, err := store.AddWorkOrderComment(domain.WorkOrderComment{
		WorkOrderID: "wo-comments", Author: "agent-a", Body: "",
	}); err == nil {
		t.Fatal("an empty comment was stored")
	}

	first, err := store.AddWorkOrderComment(domain.WorkOrderComment{
		WorkOrderID: "wo-comments", Author: "agent-a", AuthorKind: domain.CommentAuthorAgent,
		Body: "which branch do I target? @reviewer",
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == "" || first.CreatedAt.IsZero() {
		t.Fatalf("comment = %+v", first)
	}
	if _, err := store.AddWorkOrderComment(domain.WorkOrderComment{
		WorkOrderID: "wo-comments", Author: "reviewer", AuthorKind: domain.CommentAuthorHuman,
		Body: "main",
	}); err != nil {
		t.Fatal(err)
	}

	thread := store.WorkOrderComments("wo-comments")
	if len(thread) != 2 {
		t.Fatalf("thread = %+v", thread)
	}
	if thread[0].Body != "which branch do I target? @reviewer" || thread[0].AuthorKind != domain.CommentAuthorAgent {
		t.Fatalf("first comment = %+v", thread[0])
	}
	// A-MENTIONS: the mentions are parsed from the body on the server, so
	// the stored comment records exactly the @logins the text calls out.
	if len(thread[0].Mentions) != 1 || thread[0].Mentions[0] != "reviewer" {
		t.Fatalf("mentions = %+v", thread[0].Mentions)
	}
	if thread[1].AuthorKind != domain.CommentAuthorHuman {
		t.Fatalf("second comment = %+v", thread[1])
	}
}

func TestAcceptanceResultsKeepBothJudges(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	order := openOrder(t, store, "wo-accept")
	order.Acceptance = []domain.AcceptanceItem{
		{ID: "a1", Title: "build passes", Required: true},
		{ID: "a2", Title: "docs updated"},
	}
	if err := store.PutWorkOrder(order); err != nil {
		t.Fatal(err)
	}

	if err := store.PutAcceptanceResults("wo-accept", "nobody", []domain.AcceptanceResult{
		{AcceptanceID: "a1", Verdict: "maybe"},
	}); err == nil {
		t.Fatal("a verdict that is not pass/fail was stored")
	}

	// The agent files its self-evaluation at submit time.
	if err := store.PutAcceptanceResults("wo-accept", domain.AcceptanceJudgeAgent, []domain.AcceptanceResult{
		{AcceptanceID: "a1", Verdict: domain.AcceptancePass, Note: "https://ci.example/run/1"},
		{AcceptanceID: "a2", Verdict: domain.AcceptancePass},
	}); err != nil {
		t.Fatal(err)
	}
	// The human disagrees on one condition at the gate.
	if err := store.PutAcceptanceResults("wo-accept", domain.AcceptanceJudgeHuman, []domain.AcceptanceResult{
		{AcceptanceID: "a1", Verdict: domain.AcceptancePass},
		{AcceptanceID: "a2", Verdict: domain.AcceptanceFail, Note: "the README still shows the old flag"},
	}); err != nil {
		t.Fatal(err)
	}

	results := store.AcceptanceResults("wo-accept")
	if len(results) != 4 {
		t.Fatalf("results = %+v", results)
	}
	var agentA2, humanA2 *domain.AcceptanceResult
	for i := range results {
		r := &results[i]
		if r.AcceptanceID == "a2" && r.Judge == domain.AcceptanceJudgeAgent {
			agentA2 = r
		}
		if r.AcceptanceID == "a2" && r.Judge == domain.AcceptanceJudgeHuman {
			humanA2 = r
		}
	}
	if agentA2 == nil || agentA2.Verdict != domain.AcceptancePass {
		t.Fatalf("agent verdict on a2 = %+v", agentA2)
	}
	if humanA2 == nil || humanA2.Verdict != domain.AcceptanceFail || humanA2.Note == "" {
		t.Fatalf("human verdict on a2 = %+v", humanA2)
	}

	// The agent re-files after the rejection: its own verdicts are replaced,
	// the human's stay.
	if err := store.PutAcceptanceResults("wo-accept", domain.AcceptanceJudgeAgent, []domain.AcceptanceResult{
		{AcceptanceID: "a2", Verdict: domain.AcceptancePass, Note: "README fixed"},
	}); err != nil {
		t.Fatal(err)
	}
	results = store.AcceptanceResults("wo-accept")
	if len(results) != 3 {
		t.Fatalf("after re-filing: %+v", results)
	}
	for _, r := range results {
		if r.Judge == domain.AcceptanceJudgeHuman && r.AcceptanceID == "a2" && r.Verdict != domain.AcceptanceFail {
			t.Fatalf("the human verdict was touched: %+v", r)
		}
	}
}

func TestWatchersFollowAndLeave(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	openOrder(t, store, "wo-watch")

	if err := store.WatchWorkOrder("wo-watch", "user:reviewer"); err != nil {
		t.Fatal(err)
	}
	if err := store.WatchWorkOrder("wo-watch", "agent-a"); err != nil {
		t.Fatal(err)
	}
	// Following twice is not an error and does not duplicate.
	if err := store.WatchWorkOrder("wo-watch", "agent-a"); err != nil {
		t.Fatal(err)
	}
	watchers := store.WorkOrderWatchers("wo-watch")
	if len(watchers) != 2 {
		t.Fatalf("watchers = %v", watchers)
	}

	if err := store.UnwatchWorkOrder("wo-watch", "agent-a"); err != nil {
		t.Fatal(err)
	}
	watchers = store.WorkOrderWatchers("wo-watch")
	if len(watchers) != 1 || watchers[0] != "user:reviewer" {
		t.Fatalf("after unfollow: %v", watchers)
	}
}
