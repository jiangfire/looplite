package domain

import "time"

// The collaboration surface of a work order (规格二): comments carry the
// discussion, events carry the timeline, acceptance results carry the
// per-condition verdicts and watchers carry who cares about the order.

// Who wrote a comment. An agent and a human speak in the same thread.
const (
	CommentAuthorAgent = "agent"
	CommentAuthorHuman = "human"
)

// Event types beyond the state machine actions: a handoff changes who holds
// the order without a status move of its own.
const (
	WorkOrderEventHandoff = "handoff"
)

// Who judged an acceptance condition. The agent files its self-evaluation,
// the human files the verdict of the manual gate; both stay on record.
const (
	AcceptanceJudgeAgent = "agent"
	AcceptanceJudgeHuman = "human"
)

// The verdict on one acceptance condition.
const (
	AcceptancePass = "pass"
	AcceptanceFail = "fail"
)

// WorkOrderComment is one message in the discussion thread of a work order:
// an agent asks, a human answers, either side can @-mention.
type WorkOrderComment struct {
	ID          string `json:"id"`
	WorkOrderID string `json:"workOrderId"`
	Author      string `json:"author"`
	AuthorKind  string `json:"authorKind"` // agent | human
	Body        string `json:"body"`
	// Mentions are the accounts the comment calls out. The pull-based
	// notification (D24) reads them to mark an order as mentioning me.
	Mentions  []string  `json:"mentions,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// WorkOrderEvent is one line of the timeline: who moved the order to which
// step, when. The system writes it automatically on every state change; the
// handoff event records a change of holder.
type WorkOrderEvent struct {
	ID          string `json:"id"`
	WorkOrderID string `json:"workOrderId"`
	// Type is the state machine action (claim, start, submit, approve, ...) or
	// handoff.
	Type  string `json:"type"`
	Actor string `json:"actor"`
	// NodeID is the flow node the order sat on when the event happened. The
	// metrics of D25 (node duration, gate returns) derive from it.
	NodeID string `json:"nodeId,omitempty"`
	// Detail carries the free-text payload of the event: the progress note,
	// the block reason, the reject opinion.
	Detail    string    `json:"detail,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// AcceptanceResult is the verdict on one acceptance condition, filed by the
// agent (self-evaluation at submit time) or by the human (the verdict of the
// manual gate). Both stay on record, so a rejection can be traced back to
// what the agent claimed.
type AcceptanceResult struct {
	WorkOrderID  string `json:"workOrderId"`
	AcceptanceID string `json:"acceptanceId"`
	Judge        string `json:"judge"` // agent | human
	Verdict      string `json:"verdict"`
	// Note is the evidence for the verdict: a link, a log excerpt, the reason
	// a condition fails.
	Note     string    `json:"note,omitempty"`
	JudgedAt time.Time `json:"judgedAt"`
}

// WorkOrderWatcher is one account or agent that follows a work order.
type WorkOrderWatcher struct {
	WorkOrderID string    `json:"workOrderId"`
	Watcher     string    `json:"watcher"`
	CreatedAt   time.Time `json:"createdAt"`
}
