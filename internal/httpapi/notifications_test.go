package httpapi

import (
	"net/http"
	"testing"
)

// TestAMentionReachesTheRightInbox walks the A-MENTIONS flow over HTTP:
// the server parses @logins out of a comment body, one notification per
// existing recipient lands, and only the recipient reads and marks it.
func TestAMentionReachesTheRightInbox(t *testing.T) {
	router, store := newTestRouter(t)
	seedProject(t, store, "p1")
	boss := humanClient(t, router, store, "boss")
	peer := humanClient(t, router, store, "peer")

	status, created := boss.do(http.MethodPost, "/api/work-orders", map[string]any{
		"projectId": "p1", "title": "导出报表",
	})
	if status != http.StatusCreated {
		t.Fatalf("create = %d %v", status, created)
	}
	order := created["workOrder"].(map[string]any)
	id := order["id"].(string)

	// One body that calls out an existing login, an unknown login and the
	// author itself — the duplicate exercises the dedupe.
	status, answer := boss.do(http.MethodPost, "/api/work-orders/"+id+"/comments", map[string]any{
		"body": "@peer 数据齐了，@peer 再提一次，@ghost 和 @boss 不用动",
	})
	if status != http.StatusCreated {
		t.Fatalf("comment = %d %v", status, answer)
	}

	status, inbox := peer.do(http.MethodGet, "/api/notifications", nil)
	if status != http.StatusOK {
		t.Fatalf("peer inbox = %d %v", status, inbox)
	}
	if inbox["unread"].(float64) != 1 {
		t.Fatalf("peer unread = %v, want 1 (dedupe, unknown login and self dropped)", inbox["unread"])
	}
	entries := inbox["notifications"].([]any)
	if len(entries) != 1 {
		t.Fatalf("peer inbox holds %d entries, want 1", len(entries))
	}
	entry := entries[0].(map[string]any)
	if entry["recipient"] != "peer" || entry["workOrderId"] != id {
		t.Fatalf("entry = %+v", entry)
	}
	if entry["readAt"] != nil {
		t.Fatalf("a fresh entry is already read: %+v", entry)
	}

	// The author stays quiet, the unknown login does not exist.
	status, bossInbox := boss.do(http.MethodGet, "/api/notifications", nil)
	if status != http.StatusOK || bossInbox["unread"].(float64) != 0 {
		t.Fatalf("boss inbox = %d %v", status, bossInbox)
	}

	// Only the recipient marks read; a foreign id or an unknown id is 404.
	notificationID := entry["id"].(string)
	status, answer = boss.do(http.MethodPost, "/api/notifications/"+notificationID+"/read", nil)
	if status != http.StatusNotFound {
		t.Fatalf("boss marked peer's entry = %d, want 404", status)
	}
	status, answer = peer.do(http.MethodPost, "/api/notifications/notif-none/read", nil)
	if status != http.StatusNotFound {
		t.Fatalf("unknown id = %d, want 404", status)
	}

	status, answer = peer.do(http.MethodPost, "/api/notifications/"+notificationID+"/read", nil)
	if status != http.StatusOK {
		t.Fatalf("mark = %d %v", status, answer)
	}
	marked := answer["notification"].(map[string]any)
	if marked["readAt"] == nil {
		t.Fatalf("readAt missing: %+v", marked)
	}
	if marked["id"] != notificationID {
		t.Fatalf("marked entry = %+v", marked)
	}
	// Marking again is idempotent and the unread count is down to zero.
	status, answer = peer.do(http.MethodPost, "/api/notifications/"+notificationID+"/read", nil)
	if status != http.StatusOK {
		t.Fatalf("re-mark = %d %v", status, answer)
	}
	status, inbox = peer.do(http.MethodGet, "/api/notifications", nil)
	if status != http.StatusOK || inbox["unread"].(float64) != 0 {
		t.Fatalf("peer inbox after mark = %d %v", status, inbox)
	}
	if len(inbox["notifications"].([]any)) != 1 {
		t.Fatalf("marking removed the entry: %+v", inbox)
	}
}
