package domain

// Tests of the issue move table (A5 ruling ③): the ladder goes up one rung
// at a time, a live issue may be cancelled, and there is no reopen.
import "testing"

func TestIssueMovesFollowTheLadder(t *testing.T) {
	legal := [][2]string{
		{IssueOpen, IssueInProgress},
		{IssueOpen, IssueCancelled},
		{IssueInProgress, IssueDone},
		{IssueInProgress, IssueCancelled},
	}
	for _, move := range legal {
		if !LegalIssueMove(move[0], move[1]) {
			t.Fatalf("%s → %s is legal, refused", move[0], move[1])
		}
	}
	illegal := [][2]string{
		{IssueOpen, IssueDone},       // one rung at a time
		{IssueDone, IssueOpen},       // no reopen
		{IssueDone, IssueInProgress}, // no reopen
		{IssueDone, IssueCancelled},  // settled is settled
		{IssueCancelled, IssueOpen},  // no reopen
		{IssueCancelled, IssueInProgress},
	}
	for _, move := range illegal {
		if LegalIssueMove(move[0], move[1]) {
			t.Fatalf("%s → %s is refused, allowed", move[0], move[1])
		}
	}
}
