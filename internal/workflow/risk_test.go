package workflow

// The nine risk rules of A8, as pure-function tests: no llm import, no
// clock, no store — the same pair of definitions always grades the same.

import (
	"testing"

	"looplite/internal/domain"
)

// riskBase is the diff fixture: an agent node, a second agent node, an
// approval gate — the shape the reorder case needs.
func riskBase() domain.WorkflowDefinition {
	return domain.WorkflowDefinition{
		ID: "flow", Name: "流程", Description: "two workers and a gate",
		Nodes: []domain.WorkflowNode{
			{
				ID: "prep", Name: "准备", Type: NodeAgent, Role: "开发",
				RolePrompt: "准备材料",
				Acceptance: []domain.AcceptanceItem{{ID: "p1", Title: "材料齐", Required: true}},
			},
			{
				ID: "work", Name: "实现", Type: NodeAgent, Role: "开发",
				RolePrompt: "实现需求",
				Acceptance: []domain.AcceptanceItem{
					{ID: "w1", Title: "构建通过", Detail: "go build 全绿", Required: true},
				},
			},
			{
				ID: "gate", Name: "交付确认", Type: NodeApproval,
				TaskPrompt: "逐条确认",
				Acceptance: []domain.AcceptanceItem{{ID: "g1", Title: "必过项全过", Required: true}},
			},
		},
		Edges: []domain.WorkflowEdge{
			{ID: "e1", Source: "prep", Target: "work", When: "success"},
			{ID: "e2", Source: "work", Target: "gate", When: "success"},
		},
	}
}

func levelOf(t *testing.T, before, after domain.WorkflowDefinition) domain.RiskVerdict {
	t.Helper()
	return ClassifyRisk(before, after)
}

func wantLow(t *testing.T, verdict domain.RiskVerdict, rule string) {
	t.Helper()
	if verdict.Level != domain.RiskLow {
		t.Fatalf("level = %s (%v), want low", verdict.Level, verdict.HitRules)
	}
	if !contains(verdict.HitRules, rule) {
		t.Fatalf("hit rules %v, want %s", verdict.HitRules, rule)
	}
}

func wantHigh(t *testing.T, verdict domain.RiskVerdict, rule string) {
	t.Helper()
	if verdict.Level != domain.RiskHigh {
		t.Fatalf("level = %s (%v), want high", verdict.Level, verdict.HitRules)
	}
	if !contains(verdict.HitRules, rule) {
		t.Fatalf("hit rules %v, want %s", verdict.HitRules, rule)
	}
}

func contains(rules []string, rule string) bool {
	for _, candidate := range rules {
		if candidate == rule {
			return true
		}
	}
	return false
}

// The four whitelist rules.

func TestPromptRewordingIsLowRisk(t *testing.T) {
	def := riskBase()
	def.Nodes[0].RolePrompt = "准备全部材料，按需求清单"
	def.Nodes[1].NodePrompt = "完成后自跑一遍构建"
	wantLow(t, levelOf(t, riskBase(), def), LOW_PROMPT)
}

func TestAcceptanceWordingRefinementIsLowRisk(t *testing.T) {
	def := riskBase()
	def.Nodes[1].Acceptance[0].Title = "构建与静态检查通过"
	def.Nodes[1].Acceptance[0].Detail = "go build 与 go vet 全绿"
	wantLow(t, levelOf(t, riskBase(), def), LOW_ACCEPTANCE_WORDING)
}

func TestSafeReorderIsLowRisk(t *testing.T) {
	def := riskBase()
	def.Edges = []domain.WorkflowEdge{
		{ID: "e1", Source: "prep", Target: "work", When: "success"},
		{ID: "e2", Source: "work", Target: "gate", When: "success"},
	}
	// The trivial same-shape diff is no change at all; the real reorder
	// swaps the two worker nodes in the chain while the gate stays last.
	reordered := riskBase()
	reordered.Edges = []domain.WorkflowEdge{
		{ID: "e1", Source: "prep", Target: "gate", When: "success"},
		{ID: "e2", Source: "gate", Target: "work", When: "success"},
	}
	// prep -> gate -> work puts the gate in the middle: a different gate
	// position is NOT a safe reorder.
	wantHigh(t, levelOf(t, riskBase(), reordered), HIGH_TRANSITION)

	// A safe reorder: same node set, entry unchanged, the two workers
	// trade places through a junction.
	junction := riskBase()
	junction.Nodes[0].DefaultTarget = ""
	junction = domain.WorkflowDefinition{
		ID: "flow", Name: "流程", Description: "junction",
		Nodes: []domain.WorkflowNode{
			{ID: "prep", Name: "准备", Type: NodeAgent, RolePrompt: "准备材料"},
			{ID: "work", Name: "实现", Type: NodeAgent, RolePrompt: "实现需求"},
			{ID: "review", Name: "复审", Type: NodeAgent, RolePrompt: "复审产出"},
			{ID: "gate", Name: "交付确认", Type: NodeApproval, TaskPrompt: "逐条确认"},
		},
		Edges: []domain.WorkflowEdge{
			{ID: "e1", Source: "prep", Target: "work", When: "success"},
			{ID: "e2", Source: "work", Target: "review", When: "success"},
			{ID: "e3", Source: "review", Target: "gate", When: "success"},
		},
	}
	swapped := junction
	swapped.Edges = []domain.WorkflowEdge{
		{ID: "e1", Source: "prep", Target: "review", When: "success"},
		{ID: "e2", Source: "review", Target: "work", When: "success"},
		{ID: "e3", Source: "work", Target: "gate", When: "success"},
	}
	wantLow(t, levelOf(t, junction, swapped), LOW_REORDER)
}

func TestMetadataChangeIsLowRisk(t *testing.T) {
	def := riskBase()
	def.Nodes[1].Name = "编码实现"
	def.Nodes[1].Role = "后端"
	def.Nodes[1].Position = domain.Position{X: 120, Y: 40}
	wantLow(t, levelOf(t, riskBase(), def), LOW_METADATA)
}

// The five high-risk rules plus the structural guards.

func TestGateChangeIsHighRisk(t *testing.T) {
	def := riskBase()
	def.Nodes[2].TaskPrompt = "" // not enough: the gate struct itself must change
	gates := riskBase()
	gates.Nodes = append(gates.Nodes, domain.WorkflowNode{
		ID: "extra", Name: "复检", Type: NodeApproval, TaskPrompt: "再确认一次",
	})
	gates.Edges = append(gates.Edges, domain.WorkflowEdge{ID: "e3", Source: "gate", Target: "extra", When: "success"})
	wantHigh(t, levelOf(t, riskBase(), gates), HIGH_TRANSITION)

	commanded := riskBase()
	commanded.Nodes[0].Gates = []domain.VerificationGate{
		{ID: "cg", Name: "自检", Mode: "command", Commands: []string{"go vet ./..."}, ExecutionScope: "workspace", Required: true},
	}
	// Adding a command gate moves the gate sequence, so this reports as a
	// transition change too; the point is the verdict is high.
	verdict := levelOf(t, riskBase(), commanded)
	if verdict.Level != domain.RiskHigh {
		t.Fatalf("level = %s, want high", verdict.Level)
	}

	sameSpot := riskBase()
	sameSpot.Nodes[2].Acceptance[0].Required = true
	sameSpot.Nodes[0].Name = "准备" // no-op
	edited := riskBase()
	edited.Nodes[2].TaskPrompt = "逐条确认后再签收"
	edited.Nodes[2].Gates = []domain.VerificationGate{
		{ID: "manual", Name: "签收", Mode: "manual", Required: true, OnFailure: "reject"},
	}
	verdict = levelOf(t, riskBase(), edited)
	wantHigh(t, verdict, HIGH_GATES)
}

func TestAcceptanceRejudgedIsHighRisk(t *testing.T) {
	added := riskBase()
	added.Nodes[1].Acceptance = append(added.Nodes[1].Acceptance,
		domain.AcceptanceItem{ID: "w2", Title: "压测通过", Required: true})
	wantHigh(t, levelOf(t, riskBase(), added), HIGH_ACCEPTANCE)

	flagged := riskBase()
	flagged.Nodes[1].Acceptance[0].Required = false
	wantHigh(t, levelOf(t, riskBase(), flagged), HIGH_ACCEPTANCE)

	dropped := riskBase()
	dropped.Nodes[1].Acceptance = nil
	wantHigh(t, levelOf(t, riskBase(), dropped), HIGH_ACCEPTANCE)
}

func TestResourceChangeIsHighRisk(t *testing.T) {
	bound := riskBase()
	bound.Nodes[1].RequiredResources = []domain.ResourceRef{
		{Type: domain.ResourceTypeCLIConfig, ID: "go-toolchain"},
	}
	wantHigh(t, levelOf(t, riskBase(), bound), HIGH_RESOURCES)

	preflight := riskBase()
	preflight.Requirements = []domain.WorkflowRequirement{
		{Key: "go", Label: "Go 工具链", Setup: "resource"},
	}
	wantHigh(t, levelOf(t, riskBase(), preflight), HIGH_RESOURCES)
}

func TestTransitionChangeIsHighRisk(t *testing.T) {
	rerouted := riskBase()
	rerouted.Nodes[1].DefaultTarget = "gate"
	rerouted.Nodes[0].DefaultTarget = "gate"
	rerouted.Edges = append(rerouted.Edges, domain.WorkflowEdge{ID: "e3", Source: "prep", Target: "gate", When: "success"})
	wantHigh(t, levelOf(t, riskBase(), rerouted), HIGH_TRANSITION)

	failure := riskBase()
	failure.Nodes[1].OnFailure = "reject"
	wantHigh(t, levelOf(t, riskBase(), failure), HIGH_TRANSITION)
}

func TestContractChangeIsHighRisk(t *testing.T) {
	rework := riskBase()
	rework.Nodes[1].MaxReworks = 3
	wantHigh(t, levelOf(t, riskBase(), rework), HIGH_CONTRACT)

	artifact := riskBase()
	artifact.Nodes[1].ArtifactOutputs = []domain.ArtifactContract{
		{Name: "notes", Path: "notes.md", Required: true},
	}
	wantHigh(t, levelOf(t, riskBase(), artifact), HIGH_CONTRACT)

	approval := riskBase()
	approval.Nodes[1].Type = NodeApproval
	verdict := levelOf(t, riskBase(), approval)
	if verdict.Level != domain.RiskHigh {
		t.Fatalf("node type flip = %s, want high", verdict.Level)
	}
}

func TestScopeChangeIsHighRisk(t *testing.T) {
	scoped := riskBase()
	scoped.ProjectID = "p2"
	wantHigh(t, levelOf(t, riskBase(), scoped), HIGH_SCOPE)

	described := riskBase()
	described.Description = "另一个适用场景"
	wantHigh(t, levelOf(t, riskBase(), described), HIGH_SCOPE)
}

func TestNodeSetAndTemplateGuards(t *testing.T) {
	grown := riskBase()
	grown.Nodes = append(grown.Nodes, domain.WorkflowNode{ID: "more", Name: "加节点", Type: NodeAgent})
	wantHigh(t, levelOf(t, riskBase(), grown), HIGH_NODE_SET)

	renamed := riskBase()
	renamed.ID = "other-flow"
	wantHigh(t, levelOf(t, riskBase(), renamed), HIGH_TEMPLATE)
}

func TestIdenticalDefinitionsReportNoChange(t *testing.T) {
	verdict := levelOf(t, riskBase(), riskBase())
	if verdict.Level != domain.RiskLow {
		t.Fatalf("identical definitions graded %s", verdict.Level)
	}
	if len(verdict.HitRules) != 1 || verdict.HitRules[0] != NO_CHANGE {
		t.Fatalf("hit rules = %v, want [no_change]", verdict.HitRules)
	}
}
