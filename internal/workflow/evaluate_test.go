package workflow

// The offline evaluation gate: what the structure predicts, judged against
// the historical baseline.

import (
	"testing"

	"looplite/internal/domain"
)

func TestEvaluatePassesAHarmlessChange(t *testing.T) {
	base := riskBase()
	reworded := riskBase()
	reworded.Nodes[0].RolePrompt = "换一种说法"
	history := domain.WindowMetrics{OrdersInReview: 10, OrdersRejected: 2, AcceptanceResults: 30, AcceptanceFailed: 5}
	evaluation := OfflineEvaluate(base, reworded, history)
	if evaluation.Verdict != "pass" {
		t.Fatalf("verdict = %s (%v), want pass", evaluation.Verdict, evaluation.Findings)
	}
}

func TestEvaluateFlagsRemovedGates(t *testing.T) {
	base := riskBase()
	lighter := riskBase()
	lighter.Nodes[2].Type = NodeAgent // the approval node stops being a gate
	history := domain.WindowMetrics{OrdersInReview: 10, AcceptanceResults: 30}
	evaluation := OfflineEvaluate(base, lighter, history)
	if evaluation.Verdict != "fail" {
		t.Fatalf("removing the gate: verdict = %s, want fail", evaluation.Verdict)
	}
	if !hasFinding(evaluation.Findings, "gates_removed") {
		t.Fatalf("findings = %v, want gates_removed", evaluation.Findings)
	}
}

func TestEvaluateFlagsGrownAcceptance(t *testing.T) {
	base := riskBase()
	heavier := riskBase()
	heavier.Nodes[1].Acceptance = append(heavier.Nodes[1].Acceptance,
		domain.AcceptanceItem{ID: "w9", Title: "新条件", Required: true})
	history := domain.WindowMetrics{OrdersInReview: 10, AcceptanceResults: 30}
	evaluation := OfflineEvaluate(base, heavier, history)
	if evaluation.Verdict != "fail" || !hasFinding(evaluation.Findings, "acceptance_grew") {
		t.Fatalf("verdict = %s findings = %v, want acceptance_grew", evaluation.Verdict, evaluation.Findings)
	}
}

func TestEvaluateFlagsANewTemplateWithoutHistory(t *testing.T) {
	base := riskBase()
	changed := riskBase()
	changed.Nodes[0].RolePrompt = "改写"
	empty := domain.WindowMetrics{}
	evaluation := OfflineEvaluate(base, changed, empty)
	if evaluation.Verdict != "fail" || !hasFinding(evaluation.Findings, "no_baseline_history") {
		t.Fatalf("verdict = %s findings = %v, want no_baseline_history", evaluation.Verdict, evaluation.Findings)
	}
}

func hasFinding(findings []string, prefix string) bool {
	for _, finding := range findings {
		if len(finding) >= len(prefix) && finding[:len(prefix)] == prefix {
			return true
		}
	}
	return false
}
