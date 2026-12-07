package httpapi

import (
	"net/http"
	"strings"

	"looplite/internal/apperr"
	"looplite/internal/domain"
	"looplite/internal/repo"

	"github.com/gin-gonic/gin"
)

// notificationsHandlers serves the @mention inbox (A-MENTIONS). The list
// answers the caller's own inbox and never mutates it; marking read is an
// explicit POST scoped to the recipient. Both routes take a browser
// session or a token, and the MCP exit never sees them — notifications
// are a person's business.
type notificationsHandlers struct {
	store *repo.Store
}

func newNotificationsHandlers(store *repo.Store) *notificationsHandlers {
	return &notificationsHandlers{store: store}
}

func notificationJSON(n domain.Notification) gin.H {
	out := gin.H{
		"id":          n.ID,
		"recipient":   n.Recipient,
		"workOrderId": n.WorkOrderID,
		"commentId":   n.CommentID,
		"createdAt":   n.CreatedAt,
	}
	if n.ReadAt != nil {
		out["readAt"] = n.ReadAt
	}
	return out
}

// list answers the caller's inbox, newest first, plus the unread count
// the web rail uses for its badge. Reading never marks anything read.
func (h *notificationsHandlers) list(c *gin.Context) {
	who := mustCaller(c)
	if who.LoginName == "" {
		return
	}
	inbox := h.store.NotificationsByRecipient(who.LoginName, 200)
	out := make([]gin.H, 0, len(inbox))
	for _, n := range inbox {
		out = append(out, notificationJSON(n))
	}
	c.JSON(http.StatusOK, gin.H{"notifications": out, "unread": h.store.UnreadNotificationCount(who.LoginName)})
}

// markRead stamps read_at on one of the caller's own notifications. The
// recipient filter in the store is the ownership check, so a foreign id
// is a plain 404 — the endpoint does not confirm that an id exists.
func (h *notificationsHandlers) markRead(c *gin.Context) {
	who := mustCaller(c)
	if who.LoginName == "" {
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	notification, found := h.store.MarkNotificationRead(id, who.LoginName)
	if !found {
		fail(c, apperr.Newf(apperr.NotFound, "notification %q does not exist", id))
		return
	}
	c.JSON(http.StatusOK, gin.H{"notification": notificationJSON(notification)})
}
