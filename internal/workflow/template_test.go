package workflow

import (
	"errors"
	"testing"

	"looplite/internal/domain"
)

// linearTemplate builds a three-node chain: clarify -> build -> review, where
// review is the manual gate.
func linearTemplate() domain.WorkflowDefinition {
	return domain.WorkflowDefinition{
		ID: "tpl", Name: "linear", Description: "a linear chain",
		Nodes: []domain.WorkflowNode{
			{
				ID: "clarify", Name: "澄清", Type: NodeAgent, Role: "需求",
				RolePrompt: "你是需求角色", TaskPrompt: "澄清需求",
				Acceptance:    []domain.AcceptanceItem{{ID: "c1", Title: "需求边界写明", Required: true}},
				DefaultTarget: "build",
			},
			{
				ID: "build", Name: "实现", Type: NodeAgent, Role: "开发",
				TaskPrompt: "实现需求",
				Acceptance: []domain.AcceptanceItem{{ID: "b1", Title: "构建通过", Required: true}},
				RequiredResources: []domain.ResourceRef{
					{Type: domain.ResourceTypeCLIConfig, ID: "go-toolchain"},
					{Type: domain.ResourceTypeSkill, ID: "review-checklist", Version: 3},
				},
				Gates: []domain.VerificationGate{
					{ID: "g1", Name: "构建", Mode: "command", Commands: []string{"go build ./..."}, ExecutionScope: "workspace", Required: true},
				},
				DefaultTarget: "review",
			},
			{
				ID: "review", Name: "交付确认", Type: NodeApproval, TaskPrompt: "确认交付物",
			},
		},
	}
}

func resolverFrom(versions map[string]int) ResourceResolver {
	return func(resourceType, id string) (int, bool) {
		version, ok := versions[resourceType+"/"+id]
		return version, ok
	}
}

func TestValidateTemplateAcceptsALinearChain(t *testing.T) {
	t.Parallel()
	if err := ValidateTemplate(linearTemplate()); err != nil {
		t.Fatalf("valid template refused: %v", err)
	}
}

func TestValidateTemplateRefusesBrokenShapes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		mutate func(*domain.WorkflowDefinition)
	}{
		{"no id", func(d *domain.WorkflowDefinition) { d.ID = "" }},
		{"no nodes", func(d *domain.WorkflowDefinition) { d.Nodes = nil }},
		{"duplicate node id", func(d *domain.WorkflowDefinition) {
			d.Nodes = append(d.Nodes, d.Nodes[0])
		}},
		{"unknown node type", func(d *domain.WorkflowDefinition) { d.Nodes[0].Type = "robot" }},
		{"edge from unknown node", func(d *domain.WorkflowDefinition) {
			d.Edges = append(d.Edges, domain.WorkflowEdge{ID: "e1", Source: "ghost", Target: "build"})
		}},
		{"edge to unknown node", func(d *domain.WorkflowDefinition) {
			d.Edges = append(d.Edges, domain.WorkflowEdge{ID: "e1", Source: "build", Target: "ghost"})
		}},
		{"default target to unknown node", func(d *domain.WorkflowDefinition) {
			d.Nodes[0].DefaultTarget = "ghost"
		}},
		{"two entries", func(d *domain.WorkflowDefinition) { d.Nodes[0].DefaultTarget = "" }},
		{"success path loops", func(d *domain.WorkflowDefinition) { d.Nodes[2].DefaultTarget = "clarify" }},
		{"command gate without commands", func(d *domain.WorkflowDefinition) {
			d.Nodes[1].Gates[0].Commands = nil
		}},
		{"command gate without scope", func(d *domain.WorkflowDefinition) {
			d.Nodes[1].Gates[0].ExecutionScope = ""
		}},
		{"gate with unknown mode", func(d *domain.WorkflowDefinition) {
			d.Nodes[1].Gates[0].Mode = "psychic"
		}},
		{"resource of unknown type", func(d *domain.WorkflowDefinition) {
			d.Nodes[1].RequiredResources[0].Type = "plugin"
		}},
		{"acceptance declared twice", func(d *domain.WorkflowDefinition) {
			d.Nodes[1].Acceptance = append(d.Nodes[1].Acceptance, d.Nodes[1].Acceptance[0])
		}},
		{"unknown metric stage", func(d *domain.WorkflowDefinition) {
			d.Nodes[1].MetricStage = "lunch"
		}},
	}
	for _, tc := range cases {
		def := linearTemplate()
		tc.mutate(&def)
		if err := ValidateTemplate(def); !errors.Is(err, ErrInvalidTemplate) {
			t.Errorf("%s: got %v, want ErrInvalidTemplate", tc.name, err)
		}
	}
}

func TestEntryNodeFollowsDefaultTargetsAndEdges(t *testing.T) {
	t.Parallel()
	entry, err := EntryNode(linearTemplate())
	if err != nil {
		t.Fatal(err)
	}
	if entry.ID != "clarify" {
		t.Fatalf("entry = %q, want clarify", entry.ID)
	}

	// The same chain wired with edges instead of default targets.
	def := linearTemplate()
	for i := range def.Nodes {
		def.Nodes[i].DefaultTarget = ""
	}
	def.Edges = []domain.WorkflowEdge{
		{ID: "e1", Source: "clarify", Target: "build", When: "success"},
		{ID: "e2", Source: "build", Target: "review", When: "success"},
	}
	entry, err = EntryNode(def)
	if err != nil {
		t.Fatal(err)
	}
	if entry.ID != "clarify" {
		t.Fatalf("entry = %q, want clarify", entry.ID)
	}
}

func TestRouteDecidesTheNextNode(t *testing.T) {
	t.Parallel()
	def := linearTemplate()

	next, err := Route(def, "clarify", "success", nil)
	if err != nil || next != "build" {
		t.Fatalf("success from clarify = %q, %v", next, err)
	}
	// The last node leads nowhere: the flow ends.
	next, err = Route(def, "review", "success", nil)
	if err != nil || next != "" {
		t.Fatalf("success from review = %q, %v", next, err)
	}
	// Rejection follows the reject target.
	def.Nodes[2].RejectTo = "build"
	next, err = Route(def, "review", "reject", nil)
	if err != nil || next != "build" {
		t.Fatalf("reject from review = %q, %v", next, err)
	}
	if _, err := Route(def, "clarify", "dance", nil); err == nil {
		t.Fatal("an unknown outcome must be an error")
	}
	if _, err := Route(def, "ghost", "success", nil); err == nil {
		t.Fatal("an unknown node must be an error")
	}
}

func TestRouteJudgesConditionalEdges(t *testing.T) {
	t.Parallel()
	def := linearTemplate()
	def.Nodes[0].DefaultTarget = ""
	def.Edges = []domain.WorkflowEdge{
		{ID: "e1", Source: "clarify", Target: "build", When: "success",
			Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"backend"}}},
		{ID: "e2", Source: "clarify", Target: "review", When: "success",
			Condition: &domain.WorkflowCondition{Type: "route", Values: []string{"docs"}}},
	}

	next, err := Route(def, "clarify", "success", map[string]string{"route": "backend"})
	if err != nil || next != "build" {
		t.Fatalf("route=backend = %q, %v", next, err)
	}
	next, err = Route(def, "clarify", "success", map[string]string{"route": "docs"})
	if err != nil || next != "review" {
		t.Fatalf("route=docs = %q, %v", next, err)
	}
	// No value matches: nowhere to go.
	next, err = Route(def, "clarify", "success", map[string]string{"route": "mobile"})
	if err != nil || next != "" {
		t.Fatalf("route=mobile = %q, %v", next, err)
	}

	// An artifact condition cannot be judged from values: refused, not guessed.
	def.Edges[0].Condition = &domain.WorkflowCondition{Type: "artifact", Artifact: "report"}
	if _, err := Route(def, "clarify", "success", nil); err == nil {
		t.Fatal("an artifact condition must be an error")
	}
}

func TestBuildNodeSnapshotFreezesTheNode(t *testing.T) {
	t.Parallel()
	def := linearTemplate()
	resolve := resolverFrom(map[string]int{"cli_config/go-toolchain": 5})

	snapshot, err := BuildNodeSnapshot(def, "build", resolve)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.NodeID != "build" || snapshot.Name != "实现" || snapshot.Type != NodeAgent {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	if len(snapshot.Acceptance) != 1 || snapshot.Acceptance[0].ID != "b1" {
		t.Fatalf("acceptance = %+v", snapshot.Acceptance)
	}
	if len(snapshot.Gates) != 1 || snapshot.Gates[0].ID != "g1" {
		t.Fatalf("gates = %+v", snapshot.Gates)
	}
	// The declared resource without a version resolves to the current one; the
	// pinned version stays as declared.
	if len(snapshot.RequiredResources) != 2 ||
		snapshot.RequiredResources[0].Version != 5 ||
		snapshot.RequiredResources[1].Version != 3 {
		t.Fatalf("required resources = %+v", snapshot.RequiredResources)
	}
	// The review node is the gate still ahead.
	if len(snapshot.RemainingGates) != 1 || snapshot.RemainingGates[0].NodeID != "review" {
		t.Fatalf("remaining gates = %+v", snapshot.RemainingGates)
	}

	// From the review node nothing is ahead anymore.
	snapshot, err = BuildNodeSnapshot(def, "review", resolve)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.RemainingGates) != 0 {
		t.Fatalf("remaining gates from review = %+v", snapshot.RemainingGates)
	}
}

func TestBuildNodeSnapshotFailsLoudlyOnAMissingResource(t *testing.T) {
	t.Parallel()
	def := linearTemplate()

	// The repository does not have the declared resource.
	_, err := BuildNodeSnapshot(def, "build", resolverFrom(map[string]int{}))
	if !errors.Is(err, ErrInvalidTemplate) {
		t.Fatalf("missing resource = %v, want ErrInvalidTemplate", err)
	}
	// No resolver at all, while the node declares an unpinned resource.
	_, err = BuildNodeSnapshot(def, "build", nil)
	if !errors.Is(err, ErrInvalidTemplate) {
		t.Fatalf("nil resolver = %v, want ErrInvalidTemplate", err)
	}
	// An unknown node is an error too.
	if _, err := BuildNodeSnapshot(def, "ghost", nil); !errors.Is(err, ErrInvalidTemplate) {
		t.Fatalf("unknown node = %v, want ErrInvalidTemplate", err)
	}
}
