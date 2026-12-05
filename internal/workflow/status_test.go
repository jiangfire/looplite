package workflow

import (
	"errors"
	"testing"

	"looplite/internal/domain"
)

func TestNextStatusAllowsEveryLegalMove(t *testing.T) {
	t.Parallel()
	legal := []struct {
		from, action, want string
	}{
		{domain.WorkOrderOpen, ActionClaim, domain.WorkOrderClaimed},
		{domain.WorkOrderOpen, ActionCancel, domain.WorkOrderCancelled},
		{domain.WorkOrderClaimed, ActionStart, domain.WorkOrderInProgress},
		{domain.WorkOrderClaimed, ActionRelease, domain.WorkOrderOpen},
		{domain.WorkOrderClaimed, ActionCancel, domain.WorkOrderCancelled},
		{domain.WorkOrderInProgress, ActionProgress, domain.WorkOrderInProgress},
		{domain.WorkOrderInProgress, ActionBlock, domain.WorkOrderBlocked},
		{domain.WorkOrderInProgress, ActionSubmit, domain.WorkOrderInReview},
		{domain.WorkOrderInProgress, ActionCancel, domain.WorkOrderCancelled},
		{domain.WorkOrderBlocked, ActionUnblock, domain.WorkOrderInProgress},
		{domain.WorkOrderBlocked, ActionCancel, domain.WorkOrderCancelled},
		{domain.WorkOrderInReview, ActionApprove, domain.WorkOrderDone},
		{domain.WorkOrderInReview, ActionReject, domain.WorkOrderInProgress},
		{domain.WorkOrderInReview, ActionCancel, domain.WorkOrderCancelled},
	}
	for _, move := range legal {
		next, err := NextStatus(move.from, move.action)
		if err != nil {
			t.Errorf("NextStatus(%q, %q) returned error %v", move.from, move.action, err)
			continue
		}
		if next != move.want {
			t.Errorf("NextStatus(%q, %q) = %q, want %q", move.from, move.action, next, move.want)
		}
	}
}

func TestNextStatusRejectsIllegalMoves(t *testing.T) {
	t.Parallel()
	illegal := []struct {
		from, action string
	}{
		{domain.WorkOrderOpen, ActionStart},     // nobody started it, nobody claimed it
		{domain.WorkOrderOpen, ActionSubmit},    // nothing to review
		{domain.WorkOrderClaimed, ActionSubmit}, // work has not started
		{domain.WorkOrderClaimed, ActionApprove},
		{domain.WorkOrderInProgress, ActionClaim},   // already taken
		{domain.WorkOrderInProgress, ActionApprove}, // the human gate comes after submit
		{domain.WorkOrderBlocked, ActionSubmit},     // a blocked order is not done
		{domain.WorkOrderBlocked, ActionProgress},   // progress on a blocked order hides the block
		{domain.WorkOrderInReview, ActionProgress},  // the pen is with the reviewer
		{domain.WorkOrderDone, ActionCancel},        // final states take no action
		{domain.WorkOrderDone, ActionReject},
		{domain.WorkOrderCancelled, ActionClaim},
		{domain.WorkOrderCancelled, ActionCancel},
	}
	for _, move := range illegal {
		if next, err := NextStatus(move.from, move.action); err == nil {
			t.Errorf("NextStatus(%q, %q) = %q, want an error", move.from, move.action, next)
		}
	}
}

func TestNextStatusRejectsUnknownInput(t *testing.T) {
	t.Parallel()
	if _, err := NextStatus("archived", ActionClaim); err == nil {
		t.Error("unknown status must be an error")
	}
	if _, err := NextStatus(domain.WorkOrderOpen, "teleport"); err == nil {
		t.Error("unknown action must be an error")
	}
	if _, err := NextStatus("", ""); err == nil {
		t.Error("empty input must be an error")
	}
}

func TestNextStatusRefusalsAreErrIllegalMove(t *testing.T) {
	t.Parallel()
	for _, move := range [][2]string{
		{domain.WorkOrderOpen, ActionApprove},
		{domain.WorkOrderDone, ActionCancel},
		{"archived", ActionClaim},
	} {
		if _, err := NextStatus(move[0], move[1]); !errors.Is(err, ErrIllegalMove) {
			t.Errorf("NextStatus(%q, %q) error = %v, want ErrIllegalMove", move[0], move[1], err)
		}
	}
}

func TestActionsListsWhatAStatusAccepts(t *testing.T) {
	t.Parallel()
	got := Actions(domain.WorkOrderInProgress)
	want := []string{ActionProgress, ActionBlock, ActionSubmit, ActionCancel}
	if len(got) != len(want) {
		t.Fatalf("Actions(in_progress) = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Actions(in_progress) = %v, want %v", got, want)
		}
	}
	if Actions(domain.WorkOrderDone) != nil {
		t.Error("a final status accepts nothing")
	}
	if Actions("archived") != nil {
		t.Error("an unknown status accepts nothing")
	}
}
