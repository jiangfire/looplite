package domain

import "time"

// The statuses of an issue, the requirement entry a work order comes from
// (plan D20, A5). The set is fixed by the A5 ruling: open → in_progress →
// done, plus a cancellation from the two live states. There is no reopen.
const (
	IssueOpen       = "open"
	IssueInProgress = "in_progress"
	IssueDone       = "done"
	IssueCancelled  = "cancelled"
)

// legalIssueMoves is the whole state machine of an issue (A5 ruling ③):
// open moves to in_progress, in_progress moves to done, and both live
// states may be cancelled. The repo guards every write with it — there is
// deliberately no separate state machine, just this table and the CAS
// update beside it.
var legalIssueMoves = map[string][]string{
	IssueOpen:       {IssueInProgress, IssueCancelled},
	IssueInProgress: {IssueDone, IssueCancelled},
	IssueDone:       {},
	IssueCancelled:  {},
}

// LegalIssueMove reports whether an issue may move straight from one status
// to the other.
func LegalIssueMove(from, to string) bool {
	for _, next := range legalIssueMoves[from] {
		if next == to {
			return true
		}
	}
	return false
}

// Issue is one entry of the requirement pool: what a client needs, written
// by a person. Work orders carry out the requirement and point back at the
// issue that asked for them (work_orders.issue_id, optional). The number is
// per project, like a work order number.
type Issue struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"projectId"`
	Number      int       `json:"number"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	Status      string    `json:"status"`
	Assignee    string    `json:"assignee,omitempty"`
	Version     int64     `json:"version"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// IssueComment is one message in the discussion thread of an issue. People
// file requirements, so the thread is human work; agents reply on the work
// order that carries the requirement out.
type IssueComment struct {
	ID         string    `json:"id"`
	IssueID    string    `json:"issueId"`
	Author     string    `json:"author"`
	AuthorKind string    `json:"authorKind"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"createdAt"`
}

// IssueEvent is one line of the timeline of an issue: who moved it to which
// status, when. Status moves only — the discussion lives in the comments.
type IssueEvent struct {
	ID        string    `json:"id"`
	IssueID   string    `json:"issueId"`
	Type      string    `json:"type"`
	Actor     string    `json:"actor"`
	Detail    string    `json:"detail,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}
