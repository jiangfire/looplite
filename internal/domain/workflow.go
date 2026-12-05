package domain

import (
	"encoding/json"
	"fmt"
	"time"
)

// VerificationGate declares a check that must pass before a work order may
// leave a flow node. A command gate names the check the agent has to run and
// report; a manual gate is reviewed by a human; both are judged by the
// platform, never executed by it.
type VerificationGate struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Mode  string `json:"mode"`            // command, manual
	Stage string `json:"stage,omitempty"` // after_work, before_review
	// Commands are the checks the agent must run and report the result of.
	Commands []string `json:"commands,omitempty"`
	// ExecutionScope is required for command gates: workspace or repositories.
	ExecutionScope string `json:"executionScope,omitempty"`
	Required       bool   `json:"required"`
	OnFailure      string `json:"onFailure,omitempty"` // reject, fail, human
}

// Position is the canvas coordinate of a node.
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// WorkflowRequirement declares an external capability a flow needs before it
// can deliver end to end. The template renders the list as a preflight
// checklist, so a missing resource surfaces before the first work order is
// claimed instead of failing in the middle of a pipeline.
type WorkflowRequirement struct {
	Key    string `json:"key"`              // stable id of the required capability
	NodeID string `json:"nodeId,omitempty"` // node that depends on the capability
	Label  string `json:"label"`
	Hint   string `json:"hint,omitempty"`
	Setup  string `json:"setup,omitempty"` // resource (repository resource) | mcp
}

// WorkflowNode is one step of a flow template.
type WorkflowNode struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Type is the node kind: agent does the work, approval is a manual gate a
	// human judges.
	Type string `json:"type"`
	// Role is the name of the role the node plays, such as 开发 or 测试.
	Role string `json:"role,omitempty"`
	// RolePrompt is the brief bound to the role. The claim snapshot hands it
	// to the agent, so the template carries it instead of pointing at a
	// resource the platform does not have.
	RolePrompt string `json:"rolePrompt,omitempty"`
	// TaskPrompt is what the node asks for: 「需要确认什么」 for an approval
	// node, the brief for an agent node.
	TaskPrompt string `json:"taskPrompt,omitempty"`
	// NodePrompt adds instructions that only apply to this instance.
	NodePrompt string `json:"nodePrompt,omitempty"`
	// Acceptance holds the acceptance conditions declared on the node. They
	// are instantiated into the work order when it is created, so the agent
	// self-evaluates them one by one and the human judges them one by one.
	Acceptance []AcceptanceItem `json:"acceptance,omitempty"`
	// RequiredResources are the resources the node needs. The template
	// declares type and id; the version is resolved to the current one when
	// the order is claimed and locked into the order from then on (D23).
	RequiredResources []ResourceRef `json:"requiredResources,omitempty"`
	// Gates are the checks that guard leaving the node: a command gate names
	// a check the agent runs and reports, a manual gate is reviewed by a
	// human. The platform judges; it never executes.
	Gates []VerificationGate `json:"gates,omitempty"`
	// MetricStage assigns the node's elapsed time to a flow phase. Empty means
	// a template without a classification; "none" opts out.
	MetricStage string `json:"metricStage,omitempty"` // clarification, development, testing, none
	// ArtifactOutputs declares what the node must hand over.
	ArtifactOutputs []ArtifactContract `json:"artifactOutputs,omitempty"`
	// JoinRule decides how the node waits for its predecessors: all, any.
	JoinRule string `json:"joinRule,omitempty"`
	// DefaultTarget is where the flow continues on success.
	DefaultTarget string `json:"defaultTarget,omitempty"`
	// RejectTo is where a rejected order returns to.
	RejectTo string `json:"rejectTo,omitempty"`
	// OnFailure decides what happens when the node fails: fail, reject.
	OnFailure string `json:"onFailure,omitempty"`
	// CarryOver lists the artifacts the next node receives.
	CarryOver   []string `json:"carryOver,omitempty"`
	MaxAttempts int      `json:"maxAttempts"`
	MaxReworks  int      `json:"maxReworks"`
	Position    Position `json:"position"`
}

// ValidateWorkflowMetricStages prevents silently dropping a mistyped stage.
func ValidateWorkflowMetricStages(workflow WorkflowDefinition) error {
	for _, node := range workflow.Nodes {
		switch node.MetricStage {
		case "", "clarification", "development", "testing", "none":
		default:
			return fmt.Errorf("flow node %q has unsupported metricStage %q", node.ID, node.MetricStage)
		}
	}
	return nil
}

// ArtifactContract is the declared output of a flow node. The path is
// relative to the artifact bundle the node hands over; Markdown is the
// default interchange format.
type ArtifactContract struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	MediaType string `json:"mediaType,omitempty"`
	Required  bool   `json:"required"`
}

// WorkflowEdge connects two flow nodes.
type WorkflowEdge struct {
	ID        string             `json:"id"`
	Source    string             `json:"source"`
	Target    string             `json:"target"`
	When      string             `json:"when"` // success
	Condition *WorkflowCondition `json:"condition,omitempty"`
}

// WorkflowCondition is intentionally declarative; it is not an expression
// language.
type WorkflowCondition struct {
	Type     string          `json:"type"` // route, artifact
	Values   []string        `json:"values,omitempty"`
	Artifact string          `json:"artifact,omitempty"` // declared artifact name
	Pointer  string          `json:"pointer,omitempty"`  // JSON Pointer
	Equals   json.RawMessage `json:"equals,omitempty"`
}

// WorkflowSharing records who published a template and when.
type WorkflowSharing struct {
	By string    `json:"by,omitempty"`
	At time.Time `json:"at"`
}

// WorkflowDefinition is a flow template: the nodes, the edges between them,
// and the conditions that decide where an order goes next.
type WorkflowDefinition struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Version     int              `json:"version"`
	Revision    int              `json:"revision"`
	Status      string           `json:"status"` // draft, published, archived
	ProjectID   string           `json:"projectId,omitempty"`
	Shared      bool             `json:"shared,omitempty"`
	Sharing     *WorkflowSharing `json:"sharing,omitempty"`
	Owner       string           `json:"owner,omitempty"`
	Tags        []string         `json:"tags,omitempty"`
	Description string           `json:"description"`
	// MetricCategory is the controlled label the delivered work is counted
	// under, such as 需求开发 or Bug 修复.
	MetricCategory string `json:"metricCategory,omitempty"`
	// SOPLane is the controlled label of the role chain, such as 前端 or 后端.
	// It is orthogonal to MetricCategory: the category answers "需求还是 Bug",
	// the lane answers "哪条角色链".
	SOPLane string `json:"sopLane,omitempty"`
	// Generic marks a platform-level template that every project may copy.
	Generic bool `json:"generic,omitempty"`
	// SourceTemplateVersion records the platform version at copy time.
	SourceTemplateVersion int `json:"sourceTemplateVersion,omitempty"`
	// Requirements lists the capabilities the flow needs.
	Requirements []WorkflowRequirement `json:"requirements,omitempty"`
	// Preview is the optional browsable delivery contract. It is frozen into
	// the work order so a later template edit cannot change the acceptance
	// baseline of an order that is already running.
	Preview   *PreviewContract `json:"preview,omitempty"`
	Nodes     []WorkflowNode   `json:"nodes"`
	Edges     []WorkflowEdge   `json:"edges"`
	CreatedAt time.Time        `json:"createdAt"`
	UpdatedAt time.Time        `json:"updatedAt"`
}

// WorkflowMetrics aggregates the work orders that ran through one template.
type WorkflowMetrics struct {
	WorkflowID      string               `json:"workflowId"`
	TotalOrders     int                  `json:"totalOrders"`
	ActiveOrders    int                  `json:"activeOrders"`
	WaitingOrders   int                  `json:"waitingOrders"`
	DoneOrders      int                  `json:"doneOrders"`
	CancelledOrders int                  `json:"cancelledOrders"`
	ClosureRate     float64              `json:"closureRate"`
	AverageDuration int64                `json:"averageDurationMs"`
	LastOrderAt     *time.Time           `json:"lastOrderAt,omitempty"`
	LastOrderStatus string               `json:"lastOrderStatus,omitempty"`
	RecentOrders    []OrderSummary       `json:"recentOrders,omitempty"`
	NodeMetrics     []WorkflowNodeMetric `json:"nodeMetrics,omitempty"`
}

// OrderSummary is one work order counted in the metrics of a template.
type OrderSummary struct {
	ID          string    `json:"id"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	DurationMs  int64     `json:"durationMs"`
	ReworkCount int       `json:"reworkCount"`
	Artifacts   int       `json:"artifacts"`
}

// WorkflowNodeMetric aggregates the work orders that passed one node.
type WorkflowNodeMetric struct {
	NodeID          string  `json:"nodeId"`
	Name            string  `json:"name"`
	Executions      int     `json:"executions"`
	Succeeded       int     `json:"succeeded"`
	Failed          int     `json:"failed"`
	Waiting         int     `json:"waiting"`
	Reworks         int     `json:"reworks"`
	SuccessRate     float64 `json:"successRate"`
	AverageDuration int64   `json:"averageDurationMs"`
}
