package domain

import "time"

// Work order statuses. A work order is the only object an agent claims.
const (
	WorkOrderOpen       = "open"
	WorkOrderClaimed    = "claimed"
	WorkOrderInProgress = "in_progress"
	WorkOrderBlocked    = "blocked"
	WorkOrderInReview   = "in_review"
	WorkOrderDone       = "done"
	WorkOrderCancelled  = "cancelled"
)

// WorkOrder is the unit of work the platform hands out. It carries the
// requirement the agent has to satisfy, the resources it may use, and the
// acceptance conditions a human judges it against.
type WorkOrder struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Number    int    `json:"number"`
	Title     string `json:"title"`
	// Requirement is the requirement description in Markdown. The agent reads
	// this to do the work.
	Requirement string `json:"requirement"`
	// IssueID points at the source requirement. It is empty for a work order
	// a schedule rule generated.
	IssueID string `json:"issueId,omitempty"`
	// ParentIssueID points at the defect work order a defect fix came from.
	ParentIssueID string `json:"parentIssueId,omitempty"`
	// SourceWorkOrderID points at the work order whose output is the input of
	// this one.
	SourceWorkOrderID string `json:"sourceWorkOrderId,omitempty"`
	// RelatedWorkOrderIDs links this order to the orders it depends on, such
	// as the order under test.
	RelatedWorkOrderIDs []string `json:"relatedWorkOrderIds,omitempty"`
	// FlowTemplateID and FlowNodeID are the flow template instance and the
	// node the order currently sits on.
	FlowTemplateID string `json:"flowTemplateId,omitempty"`
	// FlowTemplateVersion locks the template version. The self-optimization
	// loop rewrites templates, so an unlocked order would see its acceptance
	// baseline drift while it runs.
	FlowTemplateVersion int    `json:"flowTemplateVersion,omitempty"`
	FlowNodeID          string `json:"flowNodeId,omitempty"`
	// NodeSnapshot freezes the node the order sits on. The agent reads it to
	// learn what this step is and what "done" means; a later change of the
	// template does not touch an order that is already running.
	NodeSnapshot *NodeSnapshot `json:"nodeSnapshot,omitempty"`
	// Resources is the snapshot of the resource versions taken when the order
	// was claimed.
	Resources []WorkOrderResource `json:"resources,omitempty"`
	// Acceptance holds the structured acceptance conditions. Each one is
	// judged on its own.
	Acceptance []AcceptanceItem `json:"acceptance,omitempty"`
	// Status is one of the work order states.
	Status string `json:"status"`
	// Version is the compare-and-swap version. Claiming and writing back both
	// rely on it to detect concurrent writes.
	Version   int64     `json:"version"`
	ClaimedBy string    `json:"claimedBy,omitempty"`
	ClaimedAt time.Time `json:"claimedAt,omitempty"`
	// Outputs are the delivered artifacts.
	Outputs []WorkOrderOutput `json:"outputs,omitempty"`
	// Review is the conclusion of the manual gate.
	Review    *WorkOrderReview `json:"review,omitempty"`
	CreatedAt time.Time        `json:"createdAt"`
	UpdatedAt time.Time        `json:"updatedAt"`
}

// AcceptanceItem is one condition a work order has to meet.
type AcceptanceItem struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Detail explains what "done" means for this condition.
	Detail string `json:"detail,omitempty"`
	// Required marks a condition that must pass.
	Required bool `json:"required"`
}

// WorkOrderResource is a resource version the work order is bound to.
type WorkOrderResource struct {
	Type    string `json:"type"` // cli_config | skill | mcp_server
	ID      string `json:"id"`
	Version int    `json:"version"` // locked at claim time
}

// NodeSnapshot is the snapshot of the current node taken when the order was
// claimed: it tells the agent what this step is and what "done" means. A
// template change by the self-optimization loop does not affect an order that
// is already running.
type NodeSnapshot struct {
	NodeID string `json:"nodeId"`
	Name   string `json:"name"`
	Type   string `json:"type"` // agent, approval
	// RolePrompt is the brief bound to the role of the node.
	RolePrompt string `json:"rolePrompt,omitempty"`
	// NodePrompt adds instructions for this instance of the node.
	NodePrompt string `json:"nodePrompt,omitempty"`
	// TaskPrompt is what an approval node asks its reviewer to check.
	TaskPrompt string `json:"taskPrompt,omitempty"`
	// Acceptance holds the acceptance conditions declared on the node.
	Acceptance []AcceptanceItem `json:"acceptance,omitempty"`
	// Gates holds the checks that guard leaving the node, declared on the
	// node: command gates the agent runs and reports, manual gates a human
	// reviews.
	Gates []VerificationGate `json:"gates,omitempty"`
	// RequiredResources are the resources the node needs.
	RequiredResources []ResourceRef `json:"requiredResources,omitempty"`
	// RemainingGates lists the gates still ahead of the order.
	RemainingGates []RemainingGate `json:"remainingGates,omitempty"`
}

// RemainingGate is a gate the work order still has to pass.
type RemainingGate struct {
	NodeID     string `json:"nodeId"`
	Name       string `json:"name"`
	TaskPrompt string `json:"taskPrompt,omitempty"`
}

// WorkOrderOutput is one delivered artifact. A delivery may hold several
// artifacts of different kinds.
type WorkOrderOutput struct {
	Kind  string `json:"kind"` // pr | commit | doc | log | file
	Title string `json:"title"`
	URL   string `json:"url"`
}

// WorkOrderReview is the conclusion of the manual gate.
type WorkOrderReview struct {
	Decision   string    `json:"decision"` // approved | rejected
	Reviewer   string    `json:"reviewer"`
	Note       string    `json:"note,omitempty"`
	ReviewedAt time.Time `json:"reviewedAt"`
}
