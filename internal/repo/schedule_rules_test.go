package repo

import (
	"testing"
	"time"

	"looplite/internal/domain"
	"looplite/internal/workflow"
)

// dueRule stores an enabled every-minute rule and returns it with its stored
// next run.
func dueRule(t *testing.T, store *Store, rule domain.ScheduleRule) domain.ScheduleRule {
	t.Helper()
	rule.Enabled = true
	rule.Cron = "* * * * *"
	if rule.ProjectID == "" {
		rule.ProjectID = "p1"
	}
	// The rule can only reference a project that exists (A5).
	if err := store.PutProject(domain.Project{ID: rule.ProjectID, Name: "Project " + rule.ProjectID}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutScheduleRule(rule); err != nil {
		t.Fatal(err)
	}
	stored, found := store.ScheduleRule(rule.ID)
	if !found || stored.NextRun.IsZero() {
		t.Fatalf("rule %s was not stored with a next run", rule.ID)
	}
	return stored
}

func TestScheduleRuleIsCheckedAtTheDoor(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// The project the enabled rules below reference exists, so they reach
	// the refusal meant for them (A5).
	if err := store.PutProject(domain.Project{ID: "p1", Name: "Project p1"}); err != nil {
		t.Fatal(err)
	}

	for name, rule := range map[string]domain.ScheduleRule{
		"unparsable cron": {ID: "r", Cron: "not a cron"},
		"no project":      {ID: "r", Cron: "* * * * *", Enabled: true, Title: "t"},
		"no title":        {ID: "r", Cron: "* * * * *", Enabled: true, ProjectID: "p1"},
		"ghost template": {ID: "r", Cron: "* * * * *", Enabled: true,
			ProjectID: "p1", Title: "t", FlowTemplateID: "ghost"},
	} {
		if err := store.PutScheduleRule(rule); err == nil {
			t.Fatalf("%s: the rule was stored", name)
		}
	}
}

func TestScheduleRuleFiresOneOrderAndAdvances(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	rule := dueRule(t, store, domain.ScheduleRule{
		ID: "nightly", Name: "nightly regression", Title: " nightly regression ",
		Requirement: "run the regression suite",
		Acceptance:  []domain.AcceptanceItem{{ID: "a1", Title: "报告已产出", Required: true}},
	})

	// Nothing is due before the stored moment.
	if fired, _, _ := store.FireDueScheduleRules(rule.NextRun.Add(-time.Second)); len(fired) != 0 {
		t.Fatalf("fired early: %v", fired)
	}

	fired, _, problems := store.FireDueScheduleRules(rule.NextRun)
	if len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	if len(fired) != 1 {
		t.Fatalf("fired = %v, want one order", fired)
	}
	order := fired[0]
	if order.Status != domain.WorkOrderOpen || order.ProjectID != "p1" ||
		order.Title != "nightly regression" || order.Requirement != "run the regression suite" {
		t.Fatalf("generated order = %+v", order)
	}
	if len(order.Acceptance) != 1 || order.Acceptance[0].ID != "a1" {
		t.Fatalf("generated acceptance = %v", order.Acceptance)
	}
	if order.Version != 1 || order.Number != 1 {
		t.Fatalf("generated order version/number = %d/%d", order.Version, order.Number)
	}
	// The order is really in the pool.
	if _, found := store.WorkOrder(order.ID); !found {
		t.Fatal("the generated order is not in the pool")
	}

	// The rule advanced: the same occurrence never fires twice.
	if again, _, _ := store.FireDueScheduleRules(rule.NextRun); len(again) != 0 {
		t.Fatalf("the occurrence fired twice: %v", again)
	}
	advanced, _ := store.ScheduleRule("nightly")
	if !advanced.NextRun.After(rule.NextRun) {
		t.Fatalf("next run = %v, want after %v", advanced.NextRun, rule.NextRun)
	}

	// The next occurrence falls inside the cooldown and keeps quiet —
	// TestScheduledRuleKeepsItsDistance covers that. Past the window the rule
	// fires the next order, with the next number.
	fired, _, _ = store.FireDueScheduleRules(advanced.NextRun.Add(8 * 24 * time.Hour))
	if len(fired) != 1 || fired[0].Number != 2 {
		t.Fatalf("second occurrence = %v", fired)
	}
}

func TestScheduleRuleWithTemplateLocksTheFlow(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	def, err := store.PublishFlowTemplate(deliveryTemplate("delivery", "v1-marker"), "test")
	if err != nil {
		t.Fatal(err)
	}
	rule := dueRule(t, store, domain.ScheduleRule{
		ID: "weekly", Title: "weekly delivery", FlowTemplateID: def.ID,
	})

	fired, _, problems := store.FireDueScheduleRules(rule.NextRun)
	if len(problems) != 0 || len(fired) != 1 {
		t.Fatalf("fired = %v, problems = %v", fired, problems)
	}
	order := fired[0]
	if order.FlowTemplateID != def.ID || order.FlowTemplateVersion != def.Version {
		t.Fatalf("generated order flow = %s v%d", order.FlowTemplateID, order.FlowTemplateVersion)
	}
	if order.FlowNodeID == "" {
		t.Fatal("the generated order has no entry node")
	}
	// The acceptance conditions are the union of the template's nodes.
	if len(order.Acceptance) == 0 {
		t.Fatal("the generated order has no acceptance conditions")
	}

	// The generated order is claimable like any other: the claim locks the
	// node snapshot of the template version the order was generated with.
	snapshot, err := workflow.BuildNodeSnapshot(def, order.FlowNodeID, store.ResolveCurrentVersion)
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := store.ClaimWorkOrderWithSnapshot(order.ID, "bot", order.Version, nil, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if claimed.Status != domain.WorkOrderClaimed || claimed.NodeSnapshot == nil ||
		len(claimed.NodeSnapshot.Acceptance) == 0 {
		t.Fatalf("claimed order = %+v", claimed)
	}
}

func TestScheduleRuleWithABrokenTemplateSkipsTheOccurrence(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	rule := dueRule(t, store, domain.ScheduleRule{ID: "weekly", Title: "weekly delivery"})
	// Break the rule behind the door's back: the template goes away after the
	// rule was accepted.
	if err := store.DB.Exec("UPDATE schedule_rules SET flow_template_id = ? WHERE id = ?",
		"ghost", rule.ID).Error; err != nil {
		t.Fatal(err)
	}

	fired, _, problems := store.FireDueScheduleRules(rule.NextRun)
	if len(fired) != 0 {
		t.Fatalf("a broken rule generated orders: %v", fired)
	}
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want the broken rule reported", problems)
	}
	// The occurrence is consumed: the rule does not fire on every tick.
	advanced, _ := store.ScheduleRule("weekly")
	if !advanced.NextRun.After(rule.NextRun) {
		t.Fatalf("a broken rule did not advance: %v", advanced.NextRun)
	}
}

func TestScheduledRuleKeepsItsDistance(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	rule := dueRule(t, store, domain.ScheduleRule{ID: "daily", Title: "daily report"})

	// The first occurrence fires and records the fire.
	fired, _, problems := store.FireDueScheduleRules(rule.NextRun)
	if len(problems) != 0 || len(fired) != 1 {
		t.Fatalf("first fire = %v, problems = %v", fired, problems)
	}
	afterFirst, _ := store.ScheduleRule("daily")
	if afterFirst.LastFiredAt.IsZero() {
		t.Fatal("the first fire was not recorded")
	}

	// The next occurrence falls inside the cooldown (ScheduleCooldown): the
	// rule keeps quiet, still advances, and the skip is reported.
	fired, skipped, problems := store.FireDueScheduleRules(afterFirst.NextRun)
	if len(fired) != 0 || len(problems) != 0 {
		t.Fatalf("the cooldown did not hold: %v / %v", fired, problems)
	}
	if len(skipped) != 1 || skipped[0].RuleID != "daily" {
		t.Fatalf("skipped = %v, want one skip for daily", skipped)
	}
	// The window closes on the real fire, not on the skips.
	if d := skipped[0].Until.Sub(afterFirst.LastFiredAt); d < ScheduleCooldown-time.Second || d > ScheduleCooldown+time.Second {
		t.Fatalf("skip until = %v, want ~%v", skipped[0].Until, afterFirst.LastFiredAt.Add(ScheduleCooldown))
	}
	advanced, _ := store.ScheduleRule("daily")
	if !advanced.NextRun.After(afterFirst.NextRun) {
		t.Fatalf("a skipped rule did not advance: %v", advanced.NextRun)
	}
	if !advanced.LastFiredAt.Equal(afterFirst.LastFiredAt) {
		t.Fatalf("a skip moved the last fire: %v -> %v", afterFirst.LastFiredAt, advanced.LastFiredAt)
	}

	// Eight days later the window has closed: the rule fires again, with the
	// next number.
	fired, skipped, problems = store.FireDueScheduleRules(advanced.NextRun.Add(8 * 24 * time.Hour))
	if len(problems) != 0 || len(skipped) != 0 || len(fired) != 1 {
		t.Fatalf("after the window = %v, skips = %v, problems = %v", fired, skipped, problems)
	}
	if fired[0].Number != 2 {
		t.Fatalf("order number = %d, want 2", fired[0].Number)
	}
	afterWindow, _ := store.ScheduleRule("daily")
	if !afterWindow.LastFiredAt.After(afterFirst.LastFiredAt) {
		t.Fatalf("the second fire was not recorded: %v", afterWindow.LastFiredAt)
	}
}
