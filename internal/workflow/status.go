// Package workflow is the minimal kernel of the flow domain: the work order
// state machine and, on top of it, the flow templates with their nodes, gates
// and versions. Everything here is pure judgment — the package decides what a
// legal move is, it never executes one.
package workflow

import (
	"errors"
	"fmt"

	"looplite/internal/domain"
)

// ErrIllegalMove marks every refusal of the state machine: an unknown status,
// an unknown action, or a move the machine does not allow. Callers map it to
// "bad request", as opposed to a version conflict, which is a retry.
var ErrIllegalMove = errors.New("illegal work order move")

// The actions an agent or a reviewer can take on a work order. They are the
// verbs of the state machine; the collaboration surface reuses them as event
// types.
const (
	ActionClaim    = "claim"
	ActionStart    = "start"
	ActionProgress = "progress"
	ActionBlock    = "block"
	ActionUnblock  = "unblock"
	ActionSubmit   = "submit"
	ActionApprove  = "approve"
	ActionReject   = "reject"
	ActionRelease  = "release"
	ActionCancel   = "cancel"
)

// transitions is the whole state machine, written down once:
//
//	open --claim--> claimed --start--> in_progress --submit--> in_review --approve--> done
//	                    |                   |  ^                    |
//	                    |                   v  |                    +--reject--> in_progress
//	                    |                 blocked
//	                    +--release--> open    +--unblock--> in_progress
//	any non-final state --cancel--> cancelled
//
// progress keeps the order in_progress: it is the agent saying "still working"
// and lands on the timeline without moving the order.
var transitions = map[string]map[string]string{
	domain.WorkOrderOpen: {
		ActionClaim:  domain.WorkOrderClaimed,
		ActionCancel: domain.WorkOrderCancelled,
	},
	domain.WorkOrderClaimed: {
		ActionStart:   domain.WorkOrderInProgress,
		ActionRelease: domain.WorkOrderOpen,
		ActionCancel:  domain.WorkOrderCancelled,
	},
	domain.WorkOrderInProgress: {
		ActionProgress: domain.WorkOrderInProgress,
		ActionBlock:    domain.WorkOrderBlocked,
		ActionSubmit:   domain.WorkOrderInReview,
		ActionCancel:   domain.WorkOrderCancelled,
	},
	domain.WorkOrderBlocked: {
		ActionUnblock: domain.WorkOrderInProgress,
		ActionCancel:  domain.WorkOrderCancelled,
	},
	domain.WorkOrderInReview: {
		ActionApprove: domain.WorkOrderDone,
		ActionReject:  domain.WorkOrderInProgress,
		ActionCancel:  domain.WorkOrderCancelled,
	},
}

// NextStatus returns the status a work order moves to when action is taken on
// an order in status from. An unknown status, an unknown action or a move the
// machine does not allow is an error, never a silent no-op.
func NextStatus(from, action string) (string, error) {
	moves, known := transitions[from]
	if !known {
		return "", fmt.Errorf("%w: work order status %q takes no actions", ErrIllegalMove, from)
	}
	next, allowed := moves[action]
	if !allowed {
		return "", fmt.Errorf("%w: cannot %s a work order in status %q", ErrIllegalMove, action, from)
	}
	return next, nil
}

// Actions returns the actions that are legal from a status, in a stable
// order. The exits publish it so an agent can see what an order accepts
// without trying and failing.
func Actions(from string) []string {
	moves, known := transitions[from]
	if !known {
		return nil
	}
	out := make([]string, 0, len(moves))
	for _, action := range []string{
		ActionClaim, ActionStart, ActionProgress, ActionBlock, ActionUnblock,
		ActionSubmit, ActionApprove, ActionReject, ActionRelease, ActionCancel,
	} {
		if _, ok := moves[action]; ok {
			out = append(out, action)
		}
	}
	return out
}
