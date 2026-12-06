package workflow

import (
	"errors"
	"fmt"
	"strings"

	"looplite/internal/domain"
)

// Node types of a flow template. An agent node is a step the agent works; an
// approval node is a manual gate a human judges.
const (
	NodeAgent    = "agent"
	NodeApproval = "approval"
)

// ErrInvalidTemplate marks every refusal of template validation. Callers map
// it to "bad request": the template, not the request timing, is wrong.
var ErrInvalidTemplate = errors.New("invalid flow template")

// ValidateTemplate checks a flow template before it is published: the shape
// of the nodes, the wiring of the edges and the declarations on the nodes.
// It judges, it never executes.
func ValidateTemplate(def domain.WorkflowDefinition) error {
	if strings.TrimSpace(def.ID) == "" || strings.TrimSpace(def.Name) == "" {
		return fmt.Errorf("%w: template needs an id and a name", ErrInvalidTemplate)
	}
	// The id and the name of the template land in columns of a fixed width:
	// a template that carries longer ones would be refused by one database
	// and stored by the other.
	if length := len([]rune(def.ID)); length > domain.FlowTemplateIDWidth {
		return fmt.Errorf("%w: the template has an id of %d characters, the limit is %d",
			ErrInvalidTemplate, length, domain.FlowTemplateIDWidth)
	}
	if length := len([]rune(def.Name)); length > domain.TitleWidth {
		return fmt.Errorf("%w: the template has a name of %d characters, the limit is %d",
			ErrInvalidTemplate, length, domain.TitleWidth)
	}
	if len(def.Nodes) == 0 {
		return fmt.Errorf("%w: template %q has no nodes", ErrInvalidTemplate, def.ID)
	}
	nodes := map[string]domain.WorkflowNode{}
	for _, node := range def.Nodes {
		if strings.TrimSpace(node.ID) == "" || strings.TrimSpace(node.Name) == "" {
			return fmt.Errorf("%w: a node needs an id and a name", ErrInvalidTemplate)
		}
		// The node id and the acceptance ids land in columns of a fixed
		// width: a template that carries a longer one would be refused by
		// one database and stored by the other.
		if length := len([]rune(node.ID)); length > domain.ReferenceIDWidth {
			return fmt.Errorf("%w: node %q has an id of %d characters, the limit is %d",
				ErrInvalidTemplate, node.ID, length, domain.ReferenceIDWidth)
		}
		// The node name is frozen into the snapshot of the order that sits
		// on the node; it lands in a column of a fixed width too.
		if length := len([]rune(node.Name)); length > domain.TitleWidth {
			return fmt.Errorf("%w: node %q has a name of %d characters, the limit is %d",
				ErrInvalidTemplate, node.ID, length, domain.TitleWidth)
		}
		if _, dup := nodes[node.ID]; dup {
			return fmt.Errorf("%w: node id %q is declared twice", ErrInvalidTemplate, node.ID)
		}
		switch node.Type {
		case NodeAgent, NodeApproval:
		default:
			return fmt.Errorf("%w: node %q has unknown type %q", ErrInvalidTemplate, node.ID, node.Type)
		}
		if err := validateNodeDeclarations(node); err != nil {
			return err
		}
		nodes[node.ID] = node
	}
	if err := validateEdges(def, nodes); err != nil {
		return err
	}
	if err := validatePreviewContract(def.Preview); err != nil {
		return err
	}
	if err := domain.ValidateWorkflowMetricStages(def); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidTemplate, err)
	}
	entry, err := EntryNode(def)
	if err != nil {
		return err
	}
	// The success path from the entry must reach an end without a cycle: a
	// rejected order may loop back, an order that passed may not.
	seen := map[string]bool{}
	for current := entry.ID; current != ""; {
		if seen[current] {
			return fmt.Errorf("%w: the success path loops at node %q", ErrInvalidTemplate, current)
		}
		seen[current] = true
		next, err := Route(def, current, "success", nil)
		if err != nil {
			return err
		}
		current = next
	}
	return nil
}

// validateNodeDeclarations checks what a node declares: its acceptance
// conditions, its required resources and its gates.
func validateNodeDeclarations(node domain.WorkflowNode) error {
	acceptance := map[string]bool{}
	for _, item := range node.Acceptance {
		if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Title) == "" {
			return fmt.Errorf("%w: node %q has an acceptance condition without id or title", ErrInvalidTemplate, node.ID)
		}
		// The acceptance id lands in the column of the work order's
		// conditions: it has to fit there, on every database.
		if length := len([]rune(item.ID)); length > domain.AcceptanceIDWidth {
			return fmt.Errorf("%w: node %q declares acceptance %q, whose id is %d characters, the limit is %d",
				ErrInvalidTemplate, node.ID, item.ID, length, domain.AcceptanceIDWidth)
		}
		// The title of the condition is frozen into the work order the
		// template runs on; it lands in a column of a fixed width too.
		if length := len([]rune(item.Title)); length > domain.TitleWidth {
			return fmt.Errorf("%w: node %q declares acceptance %q, whose title is %d characters, the limit is %d",
				ErrInvalidTemplate, node.ID, item.ID, length, domain.TitleWidth)
		}
		if acceptance[item.ID] {
			return fmt.Errorf("%w: node %q declares acceptance %q twice", ErrInvalidTemplate, node.ID, item.ID)
		}
		acceptance[item.ID] = true
	}
	for _, ref := range node.RequiredResources {
		switch ref.Type {
		case domain.ResourceTypeCLIConfig, domain.ResourceTypeSkill, domain.ResourceTypeMCPServer:
		default:
			return fmt.Errorf("%w: node %q requires a resource of unknown type %q", ErrInvalidTemplate, node.ID, ref.Type)
		}
		if strings.TrimSpace(ref.ID) == "" {
			return fmt.Errorf("%w: node %q requires a resource without an id", ErrInvalidTemplate, node.ID)
		}
		// The resource id is bound to the work order at claim time; it
		// lands in a column of a fixed width.
		if length := len([]rune(ref.ID)); length > domain.ResourceIDWidth {
			return fmt.Errorf("%w: node %q requires a resource %q, whose id is %d characters, the limit is %d",
				ErrInvalidTemplate, node.ID, ref.ID, length, domain.ResourceIDWidth)
		}
	}
	for _, gate := range node.Gates {
		if strings.TrimSpace(gate.ID) == "" || strings.TrimSpace(gate.Name) == "" {
			return fmt.Errorf("%w: node %q has a gate without id or name", ErrInvalidTemplate, node.ID)
		}
		switch gate.Mode {
		case "command":
			if len(gate.Commands) == 0 {
				return fmt.Errorf("%w: gate %q on node %q is a command gate without commands", ErrInvalidTemplate, gate.ID, node.ID)
			}
			if gate.ExecutionScope != "workspace" && gate.ExecutionScope != "repositories" {
				return fmt.Errorf("%w: gate %q on node %q needs an execution scope (workspace or repositories)", ErrInvalidTemplate, gate.ID, node.ID)
			}
		case "manual":
		default:
			return fmt.Errorf("%w: gate %q on node %q has unknown mode %q", ErrInvalidTemplate, gate.ID, node.ID, gate.Mode)
		}
	}
	return nil
}

// validatePreviewContract checks the preview contract a template may carry.
// Its fields land in the columns of the work order's preview, so they have
// to fit there, on every database.
func validatePreviewContract(contract *domain.PreviewContract) error {
	if contract == nil {
		return nil
	}
	if length := len([]rune(contract.KindOrStatic())); length > domain.PreviewKindWidth {
		return fmt.Errorf("%w: the preview contract has a kind of %d characters, the limit is %d",
			ErrInvalidTemplate, length, domain.PreviewKindWidth)
	}
	if length := len([]rune(contract.SourceOrDefault())); length > domain.PreviewSourcePathWidth {
		return fmt.Errorf("%w: the preview contract has a source path of %d characters, the limit is %d",
			ErrInvalidTemplate, length, domain.PreviewSourcePathWidth)
	}
	if length := len([]rune(contract.Index())); length > domain.PreviewEntryFileWidth {
		return fmt.Errorf("%w: the preview contract has an entry file of %d characters, the limit is %d",
			ErrInvalidTemplate, length, domain.PreviewEntryFileWidth)
	}
	return nil
}

// validateEdges checks that every edge connects declared nodes and that every
// routing target of a node exists.
func validateEdges(def domain.WorkflowDefinition, nodes map[string]domain.WorkflowNode) error {
	edges := map[string]bool{}
	for _, edge := range def.Edges {
		if edge.ID != "" {
			if edges[edge.ID] {
				return fmt.Errorf("%w: edge id %q is declared twice", ErrInvalidTemplate, edge.ID)
			}
			edges[edge.ID] = true
		}
		if _, ok := nodes[edge.Source]; !ok {
			return fmt.Errorf("%w: edge %q starts at unknown node %q", ErrInvalidTemplate, edge.ID, edge.Source)
		}
		if _, ok := nodes[edge.Target]; !ok {
			return fmt.Errorf("%w: edge %q ends at unknown node %q", ErrInvalidTemplate, edge.ID, edge.Target)
		}
	}
	for _, node := range def.Nodes {
		for _, target := range []string{node.DefaultTarget, node.RejectTo} {
			if target == "" {
				continue
			}
			if _, ok := nodes[target]; !ok {
				return fmt.Errorf("%w: node %q points at unknown node %q", ErrInvalidTemplate, node.ID, target)
			}
		}
	}
	return nil
}

// EntryNode returns the node a work order starts on: the one node no success
// route leads into. A success route is a success edge or a default target.
func EntryNode(def domain.WorkflowDefinition) (domain.WorkflowNode, error) {
	incoming := map[string]int{}
	for _, edge := range def.Edges {
		if edge.When == "" || edge.When == "success" {
			incoming[edge.Target]++
		}
	}
	for _, node := range def.Nodes {
		if node.DefaultTarget != "" {
			incoming[node.DefaultTarget]++
		}
	}
	var entries []domain.WorkflowNode
	for _, node := range def.Nodes {
		if incoming[node.ID] == 0 && !isRejectTarget(def, node.ID) {
			entries = append(entries, node)
		}
	}
	if len(entries) != 1 {
		return domain.WorkflowNode{}, fmt.Errorf("%w: template %q has %d entry nodes, want exactly 1", ErrInvalidTemplate, def.ID, len(entries))
	}
	return entries[0], nil
}

// isRejectTarget reports whether a node is the reject target of another node:
// such a node is reached by rejection, not by the success path, so it does not
// count as an entry even without incoming success edges.
func isRejectTarget(def domain.WorkflowDefinition, nodeID string) bool {
	for _, node := range def.Nodes {
		if node.RejectTo == nodeID {
			return true
		}
	}
	return false
}

// Route decides where a work order goes from a node, given the outcome of the
// node and the values the outcome carries. It is the pure judgment of
// condition routing: "success" follows the default target or the matching
// success edge, "reject" follows the reject target. An empty next id means
// the flow ends here.
func Route(def domain.WorkflowDefinition, fromNodeID, outcome string, values map[string]string) (string, error) {
	var from *domain.WorkflowNode
	for i := range def.Nodes {
		if def.Nodes[i].ID == fromNodeID {
			from = &def.Nodes[i]
			break
		}
	}
	if from == nil {
		return "", fmt.Errorf("%w: template %q has no node %q", ErrInvalidTemplate, def.ID, fromNodeID)
	}
	switch outcome {
	case "success":
		if from.DefaultTarget != "" {
			return from.DefaultTarget, nil
		}
	case "reject":
		return from.RejectTo, nil
	default:
		return "", fmt.Errorf("%w: unknown outcome %q", ErrIllegalMove, outcome)
	}
	next := ""
	for _, edge := range def.Edges {
		if edge.Source != fromNodeID || (edge.When != "" && edge.When != outcome) {
			continue
		}
		matched, err := conditionMatches(edge, values)
		if err != nil {
			return "", err
		}
		if !matched {
			continue
		}
		if next != "" && next != edge.Target {
			return "", fmt.Errorf("%w: node %q has two routes for outcome %q", ErrInvalidTemplate, fromNodeID, outcome)
		}
		next = edge.Target
	}
	return next, nil
}

// conditionMatches judges a declarative edge condition against the values the
// caller reports. A condition the platform cannot judge from values alone is
// an error, never a guess.
func conditionMatches(edge domain.WorkflowEdge, values map[string]string) (bool, error) {
	cond := edge.Condition
	if cond == nil {
		return true, nil
	}
	switch cond.Type {
	case "route":
		for _, value := range cond.Values {
			if values["route"] == value {
				return true, nil
			}
		}
		return false, nil
	case "artifact":
		return false, fmt.Errorf("%w: edge %q judges an artifact, which the caller must resolve before routing", ErrIllegalMove, edge.ID)
	default:
		return false, fmt.Errorf("%w: edge %q has unknown condition type %q", ErrInvalidTemplate, edge.ID, cond.Type)
	}
}

// ResourceResolver resolves a resource to the version a new claim locks in:
// the current version of the resource. It reports false when the resource
// does not exist.
type ResourceResolver func(resourceType, id string) (version int, found bool)

// BuildNodeSnapshot freezes the node a work order sits on: what this step is,
// what "done" means, what the node needs and which gates are still ahead. The
// resolver locks the declared resources to their current versions (D23); a
// declared resource that does not resolve fails the claim, loudly, instead of
// handing the agent an order it cannot satisfy.
func BuildNodeSnapshot(def domain.WorkflowDefinition, nodeID string, resolve ResourceResolver) (*domain.NodeSnapshot, error) {
	var node *domain.WorkflowNode
	for i := range def.Nodes {
		if def.Nodes[i].ID == nodeID {
			node = &def.Nodes[i]
			break
		}
	}
	if node == nil {
		return nil, fmt.Errorf("%w: template %q has no node %q", ErrInvalidTemplate, def.ID, nodeID)
	}
	snapshot := &domain.NodeSnapshot{
		NodeID: node.ID, Name: node.Name, Type: node.Type,
		RolePrompt: node.RolePrompt, NodePrompt: node.NodePrompt, TaskPrompt: node.TaskPrompt,
		Acceptance: node.Acceptance, Gates: node.Gates,
	}
	for _, ref := range node.RequiredResources {
		version := ref.Version
		if version == 0 {
			if resolve == nil {
				return nil, fmt.Errorf("%w: node %q requires %s/%s but no resolver is given", ErrInvalidTemplate, node.ID, ref.Type, ref.ID)
			}
			resolved, found := resolve(ref.Type, ref.ID)
			if !found {
				return nil, fmt.Errorf("%w: node %q requires %s/%s, which the repository does not have", ErrInvalidTemplate, node.ID, ref.Type, ref.ID)
			}
			version = resolved
		}
		snapshot.RequiredResources = append(snapshot.RequiredResources, domain.ResourceRef{
			Type: ref.Type, ID: ref.ID, Version: version,
		})
	}
	gates, err := RemainingGates(def, nodeID)
	if err != nil {
		return nil, err
	}
	snapshot.RemainingGates = gates
	return snapshot, nil
}

// RemainingGates lists the approval nodes still ahead of a node on the
// success path, in the order the flow reaches them.
func RemainingGates(def domain.WorkflowDefinition, fromNodeID string) ([]domain.RemainingGate, error) {
	var gates []domain.RemainingGate
	seen := map[string]bool{fromNodeID: true}
	current := fromNodeID
	for {
		next, err := Route(def, current, "success", nil)
		if err != nil {
			return nil, err
		}
		if next == "" {
			return gates, nil
		}
		if seen[next] {
			return nil, fmt.Errorf("%w: the success path loops at node %q", ErrInvalidTemplate, next)
		}
		seen[next] = true
		for i := range def.Nodes {
			if def.Nodes[i].ID == next && def.Nodes[i].Type == NodeApproval {
				gates = append(gates, domain.RemainingGate{
					NodeID: next, Name: def.Nodes[i].Name, TaskPrompt: def.Nodes[i].TaskPrompt,
				})
			}
		}
		current = next
	}
}

// FlowAcceptance gathers the acceptance conditions of every node of a
// template, in node order. They are the whole flow's definition of done,
// judged one by one at the manual gate. A condition id declared on two nodes
// is a template authoring error, not something to silently rename.
func FlowAcceptance(def domain.WorkflowDefinition) ([]domain.AcceptanceItem, error) {
	seen := map[string]string{}
	var out []domain.AcceptanceItem
	for _, node := range def.Nodes {
		for _, item := range node.Acceptance {
			if owner, dup := seen[item.ID]; dup {
				return nil, fmt.Errorf("%w: acceptance %q is declared on nodes %q and %q",
					ErrInvalidTemplate, item.ID, owner, node.ID)
			}
			seen[item.ID] = node.ID
			out = append(out, item)
		}
	}
	return out, nil
}
