package migrations

import (
	"testing"

	"looplite/internal/repo"
	"looplite/internal/workflow"
)

func TestScriptsAreOrderedAndComplete(t *testing.T) {
	list, err := Scripts(DialectSQLite)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) == 0 {
		t.Fatal("no scripts found")
	}
	for i := 1; i < len(list); i++ {
		if list[i].Version <= list[i-1].Version {
			t.Fatalf("scripts are not ordered: %v then %v", list[i-1].Version, list[i].Version)
		}
	}
	if list[0].Version != 1 || list[0].Name != "baseline" {
		t.Fatalf("first script = %03d_%s", list[0].Version, list[0].Name)
	}
}

func TestApplyIsIdempotent(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	first, err := Apply(store.DB)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) == 0 {
		t.Fatal("the first run applied nothing")
	}

	second, err := Apply(store.DB)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 0 {
		t.Fatalf("the second run applied %v again", second)
	}
}

func TestSplitStatementsKeepsSemicolonsInsideStrings(t *testing.T) {
	body := `
-- a comment with a ; semicolon
CREATE TABLE a (x text); /* block ; comment */
INSERT INTO a VALUES ('it''s; fine');
`
	statements := splitStatements(body)
	if len(statements) != 2 {
		t.Fatalf("split into %d statements: %v", len(statements), statements)
	}
}

// The seed script ships six flow templates (D27). Each one must decode into a
// valid WorkflowDefinition whose entry node carries acceptance conditions:
// that is what a claim hands to the agent.
func TestSeedFlowTemplatesAreValid(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := Apply(store.DB); err != nil {
		t.Fatal(err)
	}

	templates := store.FlowTemplates()
	if len(templates) != 6 {
		t.Fatalf("seeded templates = %d, want 6", len(templates))
	}
	seen := map[string]bool{}
	for _, def := range templates {
		if seen[def.ID] {
			t.Fatalf("template %q seeded twice", def.ID)
		}
		seen[def.ID] = true
		if def.Version != 1 || def.Status != "published" {
			t.Fatalf("template %q = v%d %q", def.ID, def.Version, def.Status)
		}
		if err := workflow.ValidateTemplate(def); err != nil {
			t.Fatalf("seeded template %q is invalid: %v", def.ID, err)
		}
		entry, err := workflow.EntryNode(def)
		if err != nil {
			t.Fatalf("template %q: %v", def.ID, err)
		}
		snapshot, err := workflow.BuildNodeSnapshot(def, entry.ID, nil)
		if err != nil {
			t.Fatalf("template %q: %v", def.ID, err)
		}
		if len(snapshot.Acceptance) == 0 {
			t.Fatalf("template %q: the entry node declares no acceptance conditions", def.ID)
		}
		// Every template ends in exactly one manual gate.
		gates, err := workflow.RemainingGates(def, entry.ID)
		if err != nil {
			t.Fatalf("template %q: %v", def.ID, err)
		}
		if len(gates) != 1 {
			t.Fatalf("template %q: %d approval nodes ahead of the entry, want 1", def.ID, len(gates))
		}
		// Every resource a node declares is seeded: a claim of a seeded
		// template must not fail on a missing resource.
		for _, node := range def.Nodes {
			if _, err := workflow.BuildNodeSnapshot(def, node.ID, store.ResolveCurrentVersion); err != nil {
				t.Fatalf("template %q node %q: %v", def.ID, node.ID, err)
			}
		}
	}
	for _, id := range []string{
		"generic-product-delivery", "generic-frontend-delivery", "generic-backend-delivery",
		"dev-flow", "test-flow", "defect-fix-flow",
	} {
		if !seen[id] {
			t.Fatalf("template %q is missing from the seeds", id)
		}
	}
}

// The seed resources cover every type of the repository.
func TestSeedResourcesCoverEveryType(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := Apply(store.DB); err != nil {
		t.Fatal(err)
	}
	resources := store.Resources("")
	types := map[string]int{}
	for _, resource := range resources {
		types[resource.Type]++
		if resource.Version != 1 || !resource.Current {
			t.Fatalf("seeded resource = %+v", resource)
		}
	}
	for _, resourceType := range []string{"cli_config", "skill", "mcp_server"} {
		if types[resourceType] == 0 {
			t.Fatalf("no seed resource of type %q", resourceType)
		}
	}
}
