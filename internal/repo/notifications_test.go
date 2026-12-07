package repo

import (
	"testing"

	"looplite/internal/domain"
)

// mentionOrder mints the order a comment lands on; the id is arbitrary
// because the thread does not check the order row.
func mentionComment(t *testing.T, store *Store, orderID, author, body string) domain.WorkOrderComment {
	t.Helper()
	comment, err := store.AddWorkOrderComment(domain.WorkOrderComment{
		WorkOrderID: orderID, Author: author, AuthorKind: domain.CommentAuthorAgent,
		Body: body,
	})
	if err != nil {
		t.Fatal(err)
	}
	return comment
}

func unreadOf(t *testing.T, store *Store, login string) int64 {
	t.Helper()
	return store.UnreadNotificationCount(login)
}

func TestACommentNotifiesTheLoginsItMentions(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	for _, login := range []string{"ada", "ghost-target"} {
		if err := store.PutUser(domain.User{LoginName: login, ChineseName: login}); err != nil {
			t.Fatal(err)
		}
	}

	// One comment that calls out an existing login twice, an unknown login
	// and the author itself.
	comment := mentionComment(t, store, "wo-mentions", "agent-a",
		"进展如何 @ada？顺手抄送 @ada 和 @no-such-login，@agent-a 略过")
	if len(comment.Mentions) != 3 {
		t.Fatalf("parsed mentions = %+v, want the three distinct logins", comment.Mentions)
	}

	ada := store.NotificationsByRecipient("ada", 200)
	if len(ada) != 1 {
		t.Fatalf("ada inbox = %+v, want one entry (duplicate mention, unknown login and self are dropped)", ada)
	}
	entry := ada[0]
	if entry.Recipient != "ada" || entry.WorkOrderID != "wo-mentions" || entry.CommentID != comment.ID {
		t.Fatalf("entry = %+v", entry)
	}
	if entry.ReadAt != nil {
		t.Fatalf("a fresh entry is already read: %+v", entry)
	}
	if got := unreadOf(t, store, "ada"); got != 1 {
		t.Fatalf("ada unread = %d, want 1", got)
	}
	// The unknown login and the author stay quiet: no inbox, no error.
	if got := unreadOf(t, store, "no-such-login"); got != 0 {
		t.Fatalf("unknown login unread = %d, want 0", got)
	}
	if got := unreadOf(t, store, "agent-a"); got != 0 {
		t.Fatalf("the author notified themselves: %d", got)
	}

	// A comment without mentions mints nothing.
	mentionComment(t, store, "wo-mentions", "agent-a", "no names in here")
	if got := unreadOf(t, store, "ada"); got != 1 {
		t.Fatalf("a plain comment minted a notification: ada unread = %d", got)
	}
}

// TestIssueCommentsDoNotNotify pins the card boundary: only the work
// order thread parses mentions — the issue thread is a different surface.
func TestIssueCommentsDoNotNotify(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if err := store.PutUser(domain.User{LoginName: "ada", ChineseName: "Ada"}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutProject(domain.Project{ID: "demo", Name: "Demo"}); err != nil {
		t.Fatal(err)
	}
	saved, err := store.PutIssue(domain.Issue{ProjectID: "demo", Title: "整理目录"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddIssueComment(domain.IssueComment{
		IssueID: saved.ID, Author: "agent-a", AuthorKind: domain.CommentAuthorAgent,
		Body: "@ada 看看这个",
	}); err != nil {
		t.Fatal(err)
	}
	if got := unreadOf(t, store, "ada"); got != 0 {
		t.Fatalf("an issue comment minted %d notifications, want 0", got)
	}
}

func TestMarkingReadIsPerRecipient(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if err := store.PutUser(domain.User{LoginName: "ada", ChineseName: "Ada"}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutUser(domain.User{LoginName: "bob", ChineseName: "Bob"}); err != nil {
		t.Fatal(err)
	}
	comment := mentionComment(t, store, "wo-read", "agent-a", "@ada 数据已导出")
	inbox := store.NotificationsByRecipient("ada", 200)
	if len(inbox) != 1 {
		t.Fatalf("ada inbox = %+v", inbox)
	}
	id := inbox[0].ID

	// Another login cannot mark the entry, and the id does not leak.
	if _, found := store.MarkNotificationRead(id, "bob"); found {
		t.Fatal("bob marked ada's notification")
	}
	if got := unreadOf(t, store, "ada"); got != 1 {
		t.Fatalf("ada unread = %d after a foreign mark", got)
	}
	// An unknown id is not found either.
	if _, found := store.MarkNotificationRead("notif-none", "ada"); found {
		t.Fatal("an unknown id was marked")
	}

	read, found := store.MarkNotificationRead(id, "ada")
	if !found || read.ReadAt == nil {
		t.Fatalf("mark = %+v found=%v, want the entry with readAt stamped", read, found)
	}
	if got := unreadOf(t, store, "ada"); got != 0 {
		t.Fatalf("ada unread = %d after marking, want 0", got)
	}
	// Marking twice answers the same entry without moving the stamp.
	again, found := store.MarkNotificationRead(id, "ada")
	if !found {
		t.Fatal("the marked entry disappeared")
	}
	if !again.ReadAt.Equal(*read.ReadAt) {
		t.Fatalf("re-marking moved the stamp: %v then %v", read.ReadAt, again.ReadAt)
	}
	if got := store.NotificationsByRecipient("ada", 200); len(got) == 0 || got[0].CommentID != comment.ID {
		t.Fatalf("the inbox lost the entry: %+v", got)
	}
}
