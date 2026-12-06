package repo

// Tests of the repo layer. They run against the test store OpenTest builds:
// an ephemeral in-memory SQLite database with the incremental DDL of the
// service already applied.

import (
	"reflect"
	"sync"
	"testing"
	"time"

	"looplite/internal/domain"
)

func TestOpenTestBuildsAUsableStore(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if store.DB == nil {
		t.Fatal("OpenTest returned a store without a database")
	}
	// The incremental DDL ran: every table of the platform exists.
	for _, table := range []string{
		"users", "local_accounts", "api_tokens",
		"work_orders", "work_order_acceptance", "work_order_resources",
		"work_order_outputs", "work_order_reviews", "work_order_node_snapshots",
		"work_order_comments", "work_order_events",
		"work_order_acceptance_results", "work_order_watchers",
		"schedule_rules",
		"work_order_previews", "preview_sessions", "preview_blobs",
	} {
		if !store.DB.Migrator().HasTable(table) {
			t.Fatalf("table %s is missing", table)
		}
	}
}

func TestWorkOrderTablesMatchTheWorkOrderModel(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	cases := []struct {
		model any
		table string
	}{
		{workOrderRow{}, "work_orders"},
		{workOrderAcceptanceRow{}, "work_order_acceptance"},
		{workOrderResourceRow{}, "work_order_resources"},
		{workOrderOutputRow{}, "work_order_outputs"},
		{workOrderReviewRow{}, "work_order_reviews"},
		{workOrderNodeSnapshotRow{}, "work_order_node_snapshots"},
		{workOrderCommentRow{}, "work_order_comments"},
		{workOrderEventRow{}, "work_order_events"},
		{workOrderAcceptanceResultRow{}, "work_order_acceptance_results"},
		{workOrderWatcherRow{}, "work_order_watchers"},
	}
	for _, tc := range cases {
		columns, err := store.DB.Migrator().ColumnTypes(tc.model)
		if err != nil {
			t.Fatalf("%s: %v", tc.table, err)
		}
		names := map[string]bool{}
		for _, column := range columns {
			names[column.Name()] = true
		}
		var missing []string
		typ := reflect.TypeOf(tc.model)
		for i := 0; i < typ.NumField(); i++ {
			tag := typ.Field(i).Tag.Get("gorm")
			for _, part := range splitComma(tag) {
				if len(part) > len("column:") && part[:len("column:")] == "column:" {
					name := part[len("column:"):]
					if !names[name] {
						missing = append(missing, name)
					}
				}
			}
		}
		if len(missing) > 0 {
			t.Fatalf("%s is missing columns %v", tc.table, missing)
		}
	}
}

func splitComma(tag string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(tag); i++ {
		if i == len(tag) || tag[i] == ';' {
			out = append(out, tag[start:i])
			start = i + 1
		}
	}
	return out
}

func TestClaimWorkOrderIsSingleUnderConcurrency(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	order := domain.WorkOrder{
		ID: "wo-1", ProjectID: "p1", Number: 1, Title: "first",
		Status: domain.WorkOrderOpen, Version: 3,
		Acceptance: []domain.AcceptanceItem{{ID: "a1", Title: "build passes", Required: true}},
	}
	if err := store.PutWorkOrder(order); err != nil {
		t.Fatal(err)
	}

	const claimants = 8
	var wg sync.WaitGroup
	wins := make(chan string, claimants)
	for i := 0; i < claimants; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			claimant := "agent-" + string(rune('a'+i))
			if _, err := store.ClaimWorkOrder("wo-1", claimant, 3); err == nil {
				wins <- claimant
			}
		}(i)
	}
	wg.Wait()
	close(wins)

	var winners []string
	for claimant := range wins {
		winners = append(winners, claimant)
	}
	if len(winners) != 1 {
		t.Fatalf("expected exactly one winner, got %v", winners)
	}

	claimed, found := store.WorkOrder("wo-1")
	if !found {
		t.Fatal("the work order is gone")
	}
	if claimed.Status != domain.WorkOrderClaimed || claimed.ClaimedBy != winners[0] || claimed.Version != 4 {
		t.Fatalf("claimed order = %+v", claimed)
	}

	// A second claim with the old version is refused.
	if _, err := store.ClaimWorkOrder("wo-1", "late-agent", 3); err != ErrWorkOrderConflict {
		t.Fatalf("second claim = %v, want ErrWorkOrderConflict", err)
	}
}

func TestWorkOrderRoundTripKeepsTheCollections(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	order := domain.WorkOrder{
		ID: "wo-2", ProjectID: "p1", Number: 2, Title: "round trip",
		Requirement: "do the thing", IssueID: "issue-9",
		FlowTemplateID: "tpl", FlowTemplateVersion: 7, FlowNodeID: "node-1",
		Status: domain.WorkOrderOpen, Version: 1,
		Acceptance: []domain.AcceptanceItem{
			{ID: "a1", Title: "first", Detail: "detail", Required: true},
			{ID: "a2", Title: "second"},
		},
		Resources: []domain.WorkOrderResource{
			{Type: domain.ResourceTypeCLIConfig, ID: "cfg", Version: 3},
			{Type: domain.ResourceTypeMCPServer, ID: "mcp", Version: 1},
		},
		Outputs: []domain.WorkOrderOutput{
			{Kind: "pr", Title: "the change", URL: "https://example.test/pr/1"},
		},
		Review: &domain.WorkOrderReview{
			Decision: "approved", Reviewer: "reviewer", Note: "ok",
			ReviewedAt: time.Now().UTC().Truncate(time.Second),
		},
		NodeSnapshot: &domain.NodeSnapshot{
			NodeID: "node-1", Name: "build", Type: "agent",
			RolePrompt: "you build", TaskPrompt: "check the build",
			Acceptance:        []domain.AcceptanceItem{{ID: "n1", Title: "node condition"}},
			RequiredResources: []domain.ResourceRef{{Type: domain.ResourceTypeSkill, ID: "skill", Version: 2}},
			RemainingGates:    []domain.RemainingGate{{NodeID: "gate-1", Name: "review"}},
		},
	}
	if err := store.PutWorkOrder(order); err != nil {
		t.Fatal(err)
	}

	got, found := store.WorkOrder("wo-2")
	if !found {
		t.Fatal("the work order was not stored")
	}
	if got.Requirement != order.Requirement || got.IssueID != order.IssueID ||
		got.FlowTemplateID != order.FlowTemplateID || got.FlowTemplateVersion != order.FlowTemplateVersion ||
		got.FlowNodeID != order.FlowNodeID {
		t.Fatalf("scalar fields = %+v", got)
	}
	if len(got.Acceptance) != 2 || got.Acceptance[0].ID != "a1" || !got.Acceptance[0].Required {
		t.Fatalf("acceptance = %+v", got.Acceptance)
	}
	if len(got.Resources) != 2 || got.Resources[0].Version != 3 {
		t.Fatalf("resources = %+v", got.Resources)
	}
	if len(got.Outputs) != 1 || got.Outputs[0].Kind != "pr" {
		t.Fatalf("outputs = %+v", got.Outputs)
	}
	if got.Review == nil || got.Review.Decision != "approved" || got.Review.Reviewer != "reviewer" {
		t.Fatalf("review = %+v", got.Review)
	}
	if got.NodeSnapshot == nil || got.NodeSnapshot.NodeID != "node-1" ||
		len(got.NodeSnapshot.Acceptance) != 1 || got.NodeSnapshot.Acceptance[0].ID != "n1" ||
		len(got.NodeSnapshot.RequiredResources) != 1 || got.NodeSnapshot.RequiredResources[0].ID != "skill" ||
		len(got.NodeSnapshot.RemainingGates) != 1 || got.NodeSnapshot.RemainingGates[0].NodeID != "gate-1" {
		t.Fatalf("node snapshot = %+v", got.NodeSnapshot)
	}

	// A rewrite replaces the collections instead of duplicating them.
	order.Acceptance = order.Acceptance[:1]
	order.Outputs = nil
	order.Review = nil
	if err := store.PutWorkOrder(order); err != nil {
		t.Fatal(err)
	}
	again, _ := store.WorkOrder("wo-2")
	if len(again.Acceptance) != 1 || len(again.Outputs) != 0 || again.Review != nil {
		t.Fatalf("after rewrite: acceptance=%d outputs=%d review=%v",
			len(again.Acceptance), len(again.Outputs), again.Review)
	}
}

func TestScheduleRuleParsesItsExpressionBeforeStoring(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if err := store.PutScheduleRule(domain.ScheduleRule{
		ID: "bad", Name: "broken", Cron: "not a cron",
	}); err == nil {
		t.Fatal("an unparsable expression was stored")
	}

	rule := domain.ScheduleRule{
		ID: "daily", Name: "daily build", Cron: "0 9 * * *", Enabled: true,
		ProjectID: "p1", Title: "daily build", Requirement: "build the project",
	}
	// An enabled rule can only reference a project that exists (A5).
	if err := store.PutProject(domain.Project{ID: "p1", Name: "Project p1"}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutScheduleRule(rule); err != nil {
		t.Fatal(err)
	}
	got, found := store.ScheduleRule("daily")
	if !found {
		t.Fatal("the rule was not stored")
	}
	if got.Cron != "0 9 * * *" || !got.Enabled || got.Title != "daily build" {
		t.Fatalf("rule = %+v", got)
	}
	if got.NextRun.IsZero() {
		t.Fatal("an enabled rule has no next run")
	}

	got.Enabled = false
	if err := store.PutScheduleRule(got); err != nil {
		t.Fatal(err)
	}
	disabled, _ := store.ScheduleRule("daily")
	if !disabled.NextRun.IsZero() {
		t.Fatalf("a disabled rule still fires: %v", disabled.NextRun)
	}
}

func TestUserCredentialIsSealedAndChecked(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	user := domain.User{ID: 0, LoginName: "ada", ChineseName: "Ada"}
	if err := store.PutUser(user); err != nil {
		t.Fatal(err)
	}
	stored, found := store.UserByLoginName("ada")
	if !found {
		t.Fatal("the user was not stored")
	}

	if err := store.SetUserCredential(stored.ID, "s3cret"); err != nil {
		t.Fatal(err)
	}
	if !store.CheckUserCredential(stored.ID, "s3cret") {
		t.Fatal("the right credential was refused")
	}
	if store.CheckUserCredential(stored.ID, "wrong") {
		t.Fatal("a wrong credential was accepted")
	}
	plain, err := store.UserCredential(stored.ID)
	if err != nil || plain != "s3cret" {
		t.Fatalf("credential = %q, %v", plain, err)
	}
}
