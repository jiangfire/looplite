package domain

import "time"

// The self-optimization loop (A3): a proposal records one suggested change to
// a flow template, the risk verdict a pure rule engine computed for it, and
// the outcome. Proposals are immutable records: a decision or a rollback
// fills the dedicated fields, nothing is rewritten.

// RiskLevel says whether a template change may take effect automatically.
type RiskLevel string

const (
	RiskLow  RiskLevel = "low"
	RiskHigh RiskLevel = "high"
)

// RiskVerdict is the output of the risk rule engine: a level plus the rules
// that fired. The engine is a pure function over the structural diff of two
// template versions — never the model's own judgment (D28).
type RiskVerdict struct {
	Level    RiskLevel `json:"level"`
	HitRules []string  `json:"hitRules"`
}

// Proposal statuses.
const (
	// ProposalPending waits for a human verdict (high risk, a failed
	// constraint, or a failed offline evaluation).
	ProposalPending = "pending"
	// ProposalAutoEffective took effect without a human, inside the hard
	// constraints of A8; it then sits in its observation window.
	ProposalAutoEffective = "auto_effective"
	// ProposalAdopted took effect through a human verdict.
	ProposalAdopted = "adopted"
	// ProposalRejected was turned down by a human.
	ProposalRejected = "rejected"
)

// ProposalEvaluation is the offline evaluation gate: what the structural
// change is predicted to do to the flow, judged against the historical
// baseline. A proposal enters the effect path only with a passing verdict.
type ProposalEvaluation struct {
	Verdict  string   `json:"verdict"` // pass | fail
	Findings []string `json:"findings,omitempty"`
	// Note is the written explanation. It is generated with the LLM client
	// when one is configured; its absence degrades nothing — the verdict is
	// computed, not narrated.
	Note string `json:"note,omitempty"`
}

// ProposalRollback records one rollback: which version the template went back
// to and why. Automatic on degradation inside the observation window, manual
// on human request at any time.
type ProposalRollback struct {
	ToVersion int       `json:"toVersion"`
	Reason    string    `json:"reason"` // auto:degradation:<rule> | manual:<account>
	At        time.Time `json:"at"`
	// Metrics carries the observation-window metrics that triggered an
	// automatic rollback, for the record.
	Metrics any `json:"metrics,omitempty"`
}

// WindowMetrics is the metric snapshot of one window of completed orders:
// the baseline taken before a proposal, or the observation window taken
// after it took effect. It derives from the work order timeline and the
// acceptance results the platform already writes (D25) — no side table.
type WindowMetrics struct {
	NodeDurations []NodeDurationMetric `json:"nodeDurations,omitempty"`
	// OrdersInReview counts the orders of the window that reached the
	// manual gate (a submit event); OrdersRejected counts those the gate
	// sent back (a reject event).
	OrdersInReview int `json:"ordersInReview"`
	OrdersRejected int `json:"ordersRejected"`
	// AcceptanceResults counts every filed verdict, the agent self-evaluation
	// and the human gate alike; AcceptanceFailed the fails among them. Both
	// windows count the same population, so their delta compares cleanly.
	AcceptanceResults int `json:"acceptanceResults"`
	AcceptanceFailed  int `json:"acceptanceFailed"`
}

// NodeDurationMetric is the median span of one node across the window: the
// time between the first and the last timeline event that carry the node.
type NodeDurationMetric struct {
	NodeID   string `json:"nodeId"`
	MedianMS int64  `json:"medianMs"`
	Samples  int    `json:"samples"`
}

// TemplateProposal is one suggested template change and its full history:
// the risk verdict, the offline evaluation, the constraints that gated it,
// the decision, the version it produced and any rollback.
type TemplateProposal struct {
	ID         string `json:"id"`
	TemplateID string `json:"templateId"`
	// BaseVersion is the template version the proposal starts from.
	BaseVersion int `json:"baseVersion"`
	// ProposedVersion is the template version the proposal produced when it
	// took effect; zero while it has not.
	ProposedVersion int `json:"proposedVersion,omitempty"`
	// Instruction is what the proposer asked for.
	Instruction string `json:"instruction"`
	// NewDefinition is the proposed template as a whole; the diff against
	// the base version is computed from it, never stored.
	NewDefinition WorkflowDefinition `json:"newDefinition"`
	// Risk is the rule-engine verdict over the structural diff.
	Risk RiskVerdict `json:"risk"`
	// Evaluation is the offline evaluation gate.
	Evaluation ProposalEvaluation `json:"evaluation"`
	// Baseline is the metric snapshot of the template's recent history at
	// proposal time; the observation window is judged against it.
	Baseline WindowMetrics `json:"baseline"`
	// Status tells how the proposal ended up; see the constants.
	Status string `json:"status"`
	// StatusReason records which constraint parked a proposal with a human:
	// risk_high, sample_insufficient, frequency_limit, offline_eval_failed.
	StatusReason string    `json:"statusReason,omitempty"`
	ProposedBy   string    `json:"proposedBy"`
	CreatedAt    time.Time `json:"createdAt"`
	// The decision of the human gate.
	DecidedBy    string    `json:"decidedBy,omitempty"`
	DecidedAt    time.Time `json:"decidedAt,omitempty"`
	DecisionNote string    `json:"decisionNote,omitempty"`
	// Rollback is set once the template went back off this proposal.
	Rollback *ProposalRollback `json:"rollback,omitempty"`
	// ObservedUntil marks the observation window as closed and healthy.
	ObservedUntil *time.Time `json:"observedUntil,omitempty"`
}

// Proposal statuses reason codes, for StatusReason.
const (
	ReasonRiskHigh          = "risk_high"
	ReasonSampleInsufficent = "sample_insufficient"
	ReasonFrequencyLimit    = "frequency_limit"
	ReasonOfflineEvalFailed = "offline_eval_failed"
)
