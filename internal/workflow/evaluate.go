package workflow

// The offline evaluation gate of the self-optimization loop (A3): before a
// proposal enters the effect path at all, the structural change is judged
// against the template's historical baseline. What can be computed from the
// structure is computed; what cannot is said so. The verdict is code, the
// narrative is the LLM's only second job and its absence degrades nothing.

import (
	"fmt"

	"looplite/internal/domain"
)

// OfflineEvaluate predicts what the change does to the flow and compares it
// with the historical baseline. pass lets the proposal enter the effect
// path; fail parks it with a human, whatever the risk verdict said.
func OfflineEvaluate(old, next domain.WorkflowDefinition, baseline domain.WindowMetrics) domain.ProposalEvaluation {
	evaluation := domain.ProposalEvaluation{Verdict: "pass"}

	oldGates, nextGates := gateTotal(old), gateTotal(next)
	if nextGates < oldGates {
		evaluation.Findings = append(evaluation.Findings,
			fmt.Sprintf("gates_removed:%d->%d", oldGates, nextGates))
	}
	oldConditions, nextConditions := acceptanceTotal(old), acceptanceTotal(next)
	if nextConditions > oldConditions {
		evaluation.Findings = append(evaluation.Findings,
			fmt.Sprintf("acceptance_grew:%d->%d", oldConditions, nextConditions))
	}
	if oldGates == 0 && nextGates == 0 && len(next.Nodes) > 0 {
		evaluation.Findings = append(evaluation.Findings, "no_gate_at_all")
	}
	if len(old.Nodes) > 0 && baseline.OrdersInReview == 0 && baseline.AcceptanceResults == 0 {
		evaluation.Findings = append(evaluation.Findings, "no_baseline_history")
	}

	if len(evaluation.Findings) > 0 {
		evaluation.Verdict = "fail"
	}
	return evaluation
}

// gateTotal counts the gates the flow guards an order with, node gates and
// approval nodes alike — both put a human between the work and done.
func gateTotal(def domain.WorkflowDefinition) int {
	total := 0
	for _, node := range def.Nodes {
		if len(node.Gates) > 0 || node.Type == NodeApproval {
			total++
		}
	}
	return total
}

// acceptanceTotal counts the acceptance conditions an order inherits from
// the template: the union over the nodes, the way creation instantiates it.
func acceptanceTotal(def domain.WorkflowDefinition) int {
	total := 0
	for _, node := range def.Nodes {
		total += len(node.Acceptance)
	}
	return total
}
