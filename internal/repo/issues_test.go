package repo

// Tests of the requirement pool (plan D20, A5): the write is checked at the
// door, the state machine and the CAS guard hold, and the thread and the
// timeline read back in order.

import (
	"errors"
	"testing"

	"looplite/internal/domain"
)

func seedIssue(t *testing.T, store *Store, projectID, title string) domain.Issue {
	t.Helper()
	if err := store.PutProject(domain.Project{ID: projectID, Name: "Project " + projectID}); err != nil {
		t.Fatal(err)
	}
	issue := domain.Issue{
		ProjectID: projectID, Title: title,
		Number: store.NextIssueNumber(projectID), Status: domain.IssueOpen, Version: 1,
	}
	saved, err := store.PutIssue(issue)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestAnIssueIsCheckedAtTheDoor(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if _, err := store.PutIssue(domain.Issue{Title: "no project"}); err == nil {
		t.Fatal("an issue without a project was stored")
	}
	if _, err := store.PutIssue(domain.Issue{ProjectID: "ghost", Title: "ghost project"}); err == nil {
		t.Fatal("an issue on a ghost project was stored")
	}
	if err := store.PutProject(domain.Project{ID: "p", Name: "P"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.PutIssue(domain.Issue{ProjectID: "p"}); err == nil {
		t.Fatal("an issue without a title was stored")
	}

	// An issue without an id gets one minted.
	saved, err := store.PutIssue(domain.Issue{ProjectID: "p", Title: "minted"})
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" || saved.Status != domain.IssueOpen || saved.Version != 1 {
		t.Fatalf("saved = %+v", saved)
	}
	issues := store.Issues(IssueFilter{})
	if len(issues) != 1 || issues[0].ID != saved.ID {
		t.Fatalf("issues = %+v", issues)
	}
}

func TestAnIssueMovesAlongTheLadderUnderCAS(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	issue := seedIssue(t, store, "apollo", "the ladder")

	// One rung at a time: open → done is refused before anything is written.
	if _, err := store.TransitionIssue(issue.ID, domain.IssueOpen, domain.IssueDone, issue.Version, "lead"); err == nil {
		t.Fatal("open moved straight to done")
	}

	moved, err := store.TransitionIssue(issue.ID, domain.IssueOpen, domain.IssueInProgress, issue.Version, "lead")
	if err != nil {
		t.Fatal(err)
	}
	if moved.Status != domain.IssueInProgress || moved.Version != issue.Version+1 {
		t.Fatalf("moved = %+v", moved)
	}

	// The timeline line landed with the move.
	events := store.IssueEvents(issue.ID)
	if len(events) != 1 || events[0].Actor != "lead" || events[0].Detail != "open → in_progress" {
		t.Fatalf("events = %+v", events)
	}

	// A stale view is refused, not merged.
	if _, err := store.TransitionIssue(issue.ID, domain.IssueInProgress, domain.IssueDone, issue.Version, "peer"); !errors.Is(err, ErrIssueConflict) {
		t.Fatalf("a stale move = %v, want ErrIssueConflict", err)
	}

	// The last rung, then silence: no reopen.
	done, err := store.TransitionIssue(issue.ID, domain.IssueInProgress, domain.IssueDone, moved.Version, "lead")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.TransitionIssue(issue.ID, domain.IssueDone, domain.IssueOpen, done.Version, "lead"); err == nil {
		t.Fatal("a done issue reopened")
	}
	if len(store.IssueEvents(issue.ID)) != 2 {
		t.Fatalf("the refused move left a line: %+v", store.IssueEvents(issue.ID))
	}

	// The live states may cancel.
	open := seedIssue(t, store, "apollo", "the other one")
	if _, err := store.TransitionIssue(open.ID, domain.IssueOpen, domain.IssueCancelled, open.Version, "lead"); err != nil {
		t.Fatal(err)
	}
}

func TestAnIssueKeepsItsNumberAndItsBirth(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if err := store.PutProject(domain.Project{ID: "p", Name: "P"}); err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"first", "second"} {
		issue := domain.Issue{
			ProjectID: "p", Title: title,
			Number: store.NextIssueNumber("p"), Status: domain.IssueOpen, Version: 1,
		}
		if _, err := store.PutIssue(issue); err != nil {
			t.Fatal(err)
		}
	}
	if store.NextIssueNumber("p") != 3 {
		t.Fatalf("next number = %d, want 3", store.NextIssueNumber("p"))
	}
	// Numbers count per project; another project starts from one.
	if err := store.PutProject(domain.Project{ID: "q", Name: "Q"}); err != nil {
		t.Fatal(err)
	}
	if store.NextIssueNumber("q") != 1 {
		t.Fatalf("next number of q = %d, want 1", store.NextIssueNumber("q"))
	}

	// The creation moment survives an edit.
	issues := store.Issues(IssueFilter{ProjectID: "p"})
	born := issues[1].CreatedAt
	if _, err := store.PutIssue(domain.Issue{ID: issues[1].ID, ProjectID: "p", Title: "first edited"}); err != nil {
		t.Fatal(err)
	}
	saved, _ := store.Issue(issues[1].ID)
	if saved.Title != "first edited" {
		t.Fatalf("title = %q", saved.Title)
	}
	if !saved.CreatedAt.Equal(born) {
		t.Fatalf("created = %v, want %v", saved.CreatedAt, born)
	}
}

func TestAnIssueCarriesAThreadAndAClear(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	issue := seedIssue(t, store, "apollo", "the thread")

	// A comment defaults to the agent voice and comes back with its id.
	comment, err := store.AddIssueComment(domain.IssueComment{IssueID: issue.ID, Author: "bot", Body: "looking"})
	if err != nil {
		t.Fatal(err)
	}
	if comment.ID == "" || comment.AuthorKind != domain.CommentAuthorAgent {
		t.Fatalf("comment = %+v", comment)
	}
	if _, err := store.AddIssueComment(domain.IssueComment{IssueID: issue.ID, Author: "bot"}); err == nil {
		t.Fatal("an empty comment was stored")
	}
	thread := store.IssueComments(issue.ID)
	if len(thread) != 1 || thread[0].Body != "looking" {
		t.Fatalf("thread = %+v", thread)
	}

	// An edit bumps the version; an empty string clears the assignee.
	edited, err := store.EditIssue(issue.ID, issue.Version, nil, nil, strPtr("lead"))
	if err != nil {
		t.Fatal(err)
	}
	if edited.Assignee != "lead" || edited.Version != issue.Version+1 {
		t.Fatalf("edited = %+v", edited)
	}
	cleared, err := store.EditIssue(issue.ID, edited.Version, nil, nil, strPtr(""))
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Assignee != "" {
		t.Fatalf("assignee = %q, want empty", cleared.Assignee)
	}
	if _, err := store.EditIssue(issue.ID, cleared.Version, strPtr("  "), nil, nil); err == nil {
		t.Fatal("a blank title was accepted")
	}

	// An edit against a stale version is refused.
	if _, err := store.EditIssue(issue.ID, issue.Version, strPtr("stale"), nil, nil); !errors.Is(err, ErrIssueConflict) {
		t.Fatalf("a stale edit = %v, want ErrIssueConflict", err)
	}
}

func strPtr(s string) *string { return &s }
