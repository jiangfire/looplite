package workflow

// The risk rule engine of the self-optimization loop (A3/D28): the risk of a
// template change is computed from the structural diff of two versions, in
// code, never from a model's self-assessment — a model that grades its own
// proposal holds the key to the gate it is supposed to guard.
//
// Low risk is a whitelist: a change auto-effects only when it is nothing but
// prompt wording, acceptance wording, a safe reorder or non-judging
// metadata. Everything else is high risk and waits for a human.

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"

	"looplite/internal/domain"
)

// The rule identifiers a verdict reports in HitRules. HIGH_GATES through
// HIGH_SCOPE are the five high-risk rules of the A8 catalog; the whitelist
// covers four LOW_* rules and everything else lands on HIGH_UNCLASSIFIED —
// TEMPLATE, NODE_SET, CONTRACT and UNCLASSIFIED are how that catch-all
// names its channels, so the ledger can say exactly what changed.
const (
	HIGH_SCOPE        = "HIGH_SCOPE"        // 适用范围: project, lane, category, sharing, tags, description
	HIGH_TEMPLATE     = "HIGH_TEMPLATE"     // the diff spans two different template ids
	HIGH_NODE_SET     = "HIGH_NODE_SET"     // nodes added or removed
	HIGH_GATES        = "HIGH_GATES"        // gate count, position or conditions changed
	HIGH_ACCEPTANCE   = "HIGH_ACCEPTANCE"   // acceptance entries added, removed or re-judged
	HIGH_RESOURCES    = "HIGH_RESOURCES"    // required resources or preflight requirements changed
	HIGH_TRANSITION   = "HIGH_TRANSITION"   // edges, entry node or routing fields changed
	HIGH_CONTRACT     = "HIGH_CONTRACT"     // deliverable contract or rework policy changed
	HIGH_UNCLASSIFIED = "HIGH_UNCLASSIFIED" // a change the whitelist does not describe

	LOW_PROMPT             = "LOW_PROMPT"             // node guidance wording rewritten
	LOW_ACCEPTANCE_WORDING = "LOW_ACCEPTANCE_WORDING" // acceptance wording refined, basis intact
	LOW_REORDER            = "LOW_REORDER"            // node order adjusted, gates and acceptance in place
	LOW_METADATA           = "LOW_METADATA"           // non-judging metadata only

	NO_CHANGE = "NO_CHANGE" // the two definitions are equal
)

// ClassifyRisk grades the change from old to new. It is a pure function: no
// clock, no store, no model — the same pair always yields the same verdict.
func ClassifyRisk(old, next domain.WorkflowDefinition) domain.RiskVerdict {
	var high, low []string
	highHit := func(rule string) { high = append(high, rule) }
	lowHit := func(rule string) { low = append(low, rule) }

	if strings.TrimSpace(old.ID) != strings.TrimSpace(next.ID) {
		highHit(HIGH_TEMPLATE)
	}
	if scopeChanged(old, next) {
		highHit(HIGH_SCOPE)
	}
	if requirementsChanged(old, next) {
		highHit(HIGH_RESOURCES)
	}
	if contractChanged(old.Preview, next.Preview) {
		highHit(HIGH_CONTRACT)
	}

	oldNodes := nodeMap(old)
	nextNodes := nodeMap(next)
	if len(oldNodes) != len(nextNodes) {
		highHit(HIGH_NODE_SET)
	}

	// The entry node and the edges are the routing of the flow. An edge
	// change is a reorder only while every gate keeps its position: the
	// same gate-bearing nodes at the same distance from the entry.
	if entryNodeID(old) != entryNodeID(next) {
		highHit(HIGH_TRANSITION)
	}
	if edgesChanged(old, next) {
		if gatePositionsUnchanged(old, next) && len(oldNodes) == len(nextNodes) {
			lowHit(LOW_REORDER)
		} else {
			highHit(HIGH_TRANSITION)
		}
	}

	// Per shared node: the judging core first, the wording last.
	for id, before := range oldNodes {
		after, shared := nextNodes[id]
		if !shared {
			continue
		}
		if !gatesEqual(before.Gates, after.Gates) {
			highHit(HIGH_GATES)
		}
		switch acceptanceDiff(before.Acceptance, after.Acceptance) {
		case acceptanceRejudged:
			highHit(HIGH_ACCEPTANCE)
		case acceptanceReworded:
			lowHit(LOW_ACCEPTANCE_WORDING)
		}
		if resourcesChanged(before.RequiredResources, after.RequiredResources) {
			highHit(HIGH_RESOURCES)
		}
		if before.Type != after.Type {
			highHit(HIGH_CONTRACT)
		}
		if before.DefaultTarget != after.DefaultTarget ||
			before.RejectTo != after.RejectTo ||
			before.OnFailure != after.OnFailure ||
			before.JoinRule != after.JoinRule {
			highHit(HIGH_TRANSITION)
		}
		if before.MaxAttempts != after.MaxAttempts || before.MaxReworks != after.MaxReworks ||
			carryOverChanged(before.CarryOver, after.CarryOver) ||
			artifactsChanged(before.ArtifactOutputs, after.ArtifactOutputs) {
			highHit(HIGH_CONTRACT)
		}
		if before.RolePrompt != after.RolePrompt ||
			before.TaskPrompt != after.TaskPrompt ||
			before.NodePrompt != after.NodePrompt {
			lowHit(LOW_PROMPT)
		}
		if before.Name != after.Name || before.Role != after.Role ||
			before.MetricStage != after.MetricStage || before.Position != after.Position {
			lowHit(LOW_METADATA)
		}
	}

	verdict := domain.RiskVerdict{Level: domain.RiskLow}
	if len(high) > 0 {
		verdict.Level = domain.RiskHigh
		verdict.HitRules = sorted(high)
		return verdict
	}
	if len(low) > 0 {
		verdict.HitRules = sorted(low)
		return verdict
	}
	verdict.HitRules = []string{NO_CHANGE}
	return verdict
}

// scopeChanged covers the definition-level fields that decide where the
// template applies (A8 high-risk rule 5): project binding, the controlled
// labels, visibility and the description of the applicable scenario.
func scopeChanged(old, next domain.WorkflowDefinition) bool {
	return old.ProjectID != next.ProjectID || old.SOPLane != next.SOPLane ||
		old.MetricCategory != next.MetricCategory || old.Generic != next.Generic ||
		old.Shared != next.Shared || old.Owner != next.Owner ||
		old.Description != next.Description ||
		sharingChanged(old.Sharing, next.Sharing) ||
		tagsChanged(old.Tags, next.Tags)
}

func sharingChanged(a, b *domain.WorkflowSharing) bool {
	switch {
	case a == nil && b == nil:
		return false
	case a == nil || b == nil:
		return true
	}
	return a.By != b.By || !a.At.Equal(b.At)
}

func tagsChanged(a, b []string) bool {
	if len(a) != len(b) {
		return true
	}
	left, right := sorted(a), sorted(b)
	for i := range left {
		if left[i] != right[i] {
			return true
		}
	}
	return false
}

// requirementsChanged covers the preflight capability list: it binds the
// flow to repository resources (A8 high-risk rule 3).
func requirementsChanged(old, next domain.WorkflowDefinition) bool {
	if len(old.Requirements) != len(next.Requirements) {
		return true
	}
	keys := func(list []domain.WorkflowRequirement) []string {
		out := make([]string, 0, len(list))
		for _, requirement := range list {
			out = append(out, requirement.Key+"\x00"+requirement.Setup+"\x00"+requirement.NodeID)
		}
		return sorted(out)
	}
	before, after := keys(old.Requirements), keys(next.Requirements)
	for i := range before {
		if before[i] != after[i] {
			return true
		}
	}
	return false
}

func contractChanged(a, b *domain.PreviewContract) bool {
	if a == nil && b == nil {
		return false
	}
	if a == nil || b == nil {
		return true
	}
	before, errA := json.Marshal(a)
	after, errB := json.Marshal(b)
	if errA != nil || errB != nil {
		return true
	}
	return !bytes.Equal(before, after)
}

func nodeMap(def domain.WorkflowDefinition) map[string]domain.WorkflowNode {
	out := make(map[string]domain.WorkflowNode, len(def.Nodes))
	for _, node := range def.Nodes {
		out[strings.TrimSpace(node.ID)] = node
	}
	return out
}

// entryNodeID is the flow's entry; the exported EntryNode needs the node
// itself, the diff only compares where the flow starts.
func entryNodeID(def domain.WorkflowDefinition) string {
	node, err := EntryNode(def)
	if err != nil {
		return ""
	}
	return node.ID
}

func edgesChanged(old, next domain.WorkflowDefinition) bool {
	keys := func(def domain.WorkflowDefinition) []string {
		out := make([]string, 0, len(def.Edges))
		for _, edge := range def.Edges {
			out = append(out, edge.Source+"\x00"+edge.Target+"\x00"+edge.When+
				"\x00"+conditionKey(edge.Condition))
		}
		return sorted(out)
	}
	before, after := keys(old), keys(next)
	if len(before) != len(after) {
		return true
	}
	for i := range before {
		if before[i] != after[i] {
			return true
		}
	}
	return false
}

// conditionKey renders a routing condition comparable; nil and empty render
// the same, so dropping an empty condition is not a change.
func conditionKey(condition *domain.WorkflowCondition) string {
	if condition == nil {
		return ""
	}
	raw, err := json.Marshal(condition)
	if err != nil {
		return "!unencodable"
	}
	return string(raw)
}

// gatePositionsUnchanged checks that the gate-bearing nodes kept their
// positions: same node set, each at the same rank (longest path from the
// entry). A gate that slid earlier or later in the flow is a transition
// change, not a reorder.
func gatePositionsUnchanged(old, next domain.WorkflowDefinition) bool {
	before := gatePositions(old)
	after := gatePositions(next)
	if len(before) != len(after) {
		return false
	}
	for id, rank := range before {
		if after[id] != rank {
			return false
		}
	}
	return true
}

// gatePositions maps each gate-bearing node (explicit gates or an approval
// node) to its rank in the flow.
func gatePositions(def domain.WorkflowDefinition) map[string]int {
	ranks := topologicalRanks(def)
	out := map[string]int{}
	for _, node := range def.Nodes {
		if len(node.Gates) > 0 || node.Type == NodeApproval {
			out[node.ID] = ranks[node.ID]
		}
	}
	return out
}

// topologicalRanks ranks every node by its longest path from the entry, so a
// relabeled order still reads the same.
func topologicalRanks(def domain.WorkflowDefinition) map[string]int {
	ranks := make(map[string]int, len(def.Nodes))
	for _, node := range def.Nodes {
		ranks[node.ID] = 0
	}
	for pass := 0; pass < len(def.Nodes); pass++ {
		changed := false
		for _, edge := range def.Edges {
			if next := ranks[edge.Source] + 1; next > ranks[edge.Target] {
				ranks[edge.Target] = next
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	return ranks
}

func gatesEqual(a, b []domain.VerificationGate) bool {
	if len(a) != len(b) {
		return false
	}
	key := func(gate domain.VerificationGate) string {
		return gate.ID + "\x00" + gate.Name + "\x00" + gate.Mode + "\x00" + gate.Stage +
			"\x00" + gate.ExecutionScope + "\x00" + boolKey(gate.Required) +
			"\x00" + gate.OnFailure + "\x00" + strings.Join(gate.Commands, "\x01")
	}
	left := make([]string, 0, len(a))
	for _, gate := range a {
		left = append(left, key(gate))
	}
	right := make([]string, 0, len(b))
	for _, gate := range b {
		right = append(right, key(gate))
	}
	sort.Strings(left)
	sort.Strings(right)
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

type acceptanceRelation int

const (
	acceptanceSame acceptanceRelation = iota
	acceptanceReworded
	acceptanceRejudged
)

// acceptanceDiff compares the acceptance conditions of one node. The
// judging basis of a condition is its id and its required flag; the title
// and the detail are its wording.
func acceptanceDiff(before, after []domain.AcceptanceItem) acceptanceRelation {
	basis := func(items []domain.AcceptanceItem) map[string]bool {
		out := make(map[string]bool, len(items))
		for _, item := range items {
			out[strings.TrimSpace(item.ID)] = item.Required
		}
		return out
	}
	oldBasis, nextBasis := basis(before), basis(after)
	if len(oldBasis) != len(nextBasis) {
		return acceptanceRejudged
	}
	for id, required := range oldBasis {
		nextRequired, found := nextBasis[id]
		if !found || nextRequired != required {
			return acceptanceRejudged
		}
	}
	wording := func(items []domain.AcceptanceItem) string {
		parts := make([]string, 0, len(items))
		for _, item := range items {
			parts = append(parts, item.ID+"\x00"+item.Title+"\x00"+item.Detail)
		}
		return strings.Join(sorted(parts), "\x01")
	}
	if wording(before) != wording(after) {
		return acceptanceReworded
	}
	return acceptanceSame
}

func resourcesChanged(before, after []domain.ResourceRef) bool {
	keys := func(refs []domain.ResourceRef) []string {
		out := make([]string, 0, len(refs))
		for _, ref := range refs {
			out = append(out, ref.Type+"\x00"+ref.ID)
		}
		return sorted(out)
	}
	left, right := keys(before), keys(after)
	if len(left) != len(right) {
		return true
	}
	for i := range left {
		if left[i] != right[i] {
			return true
		}
	}
	return false
}

func carryOverChanged(before, after []string) bool {
	if len(before) != len(after) {
		return true
	}
	left, right := sorted(before), sorted(after)
	for i := range left {
		if left[i] != right[i] {
			return true
		}
	}
	return false
}

func artifactsChanged(before, after []domain.ArtifactContract) bool {
	if len(before) != len(after) {
		return true
	}
	key := func(contract domain.ArtifactContract) string {
		return contract.Name + "\x00" + contract.Path + "\x00" + contract.MediaType + "\x00" + boolKey(contract.Required)
	}
	left := make([]string, 0, len(before))
	for _, contract := range before {
		left = append(left, key(contract))
	}
	right := make([]string, 0, len(after))
	for _, contract := range after {
		right = append(right, key(contract))
	}
	sort.Strings(left)
	sort.Strings(right)
	for i := range left {
		if left[i] != right[i] {
			return true
		}
	}
	return false
}

func boolKey(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

func sorted(values []string) []string {
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}
