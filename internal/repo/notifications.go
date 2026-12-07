package repo

import (
	"time"

	"looplite/internal/domain"
)

// NotificationsRepo keeps the @mention inbox (A-MENTIONS). Rows are minted
// inside the comment write path, read by their recipient and flipped to
// read through an explicit endpoint — nothing else mutates them.
type NotificationsRepo struct {
	*deps
}

// PutNotifications inserts mention rows in one call. The comment write
// path dedupes and resolves logins before calling, so the slice is
// already one row per (comment, recipient).
func (r *NotificationsRepo) PutNotifications(items []domain.Notification) error {
	if len(items) == 0 {
		return nil
	}
	rows := make([]notificationRow, 0, len(items))
	for _, n := range items {
		rows = append(rows, notificationRow{
			ID:          n.ID,
			Recipient:   n.Recipient,
			WorkOrderID: n.WorkOrderID,
			CommentID:   n.CommentID,
			ReadAt:      n.ReadAt,
			CreatedAt:   n.CreatedAt,
		})
	}
	return r.DB.Create(&rows).Error
}

// NotificationsByRecipient lists the inbox of one login, newest first.
func (r *NotificationsRepo) NotificationsByRecipient(recipient string, limit int) []domain.Notification {
	if limit <= 0 {
		limit = 200
	}
	var rows []notificationRow
	if err := r.DB.Where("recipient = ?", recipient).
		Order("created_at DESC, id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return []domain.Notification{}
	}
	out := make([]domain.Notification, 0, len(rows))
	for _, row := range rows {
		out = append(out, notificationFromRow(row))
	}
	return out
}

// UnreadNotificationCount counts the rows the recipient has not read yet.
func (r *NotificationsRepo) UnreadNotificationCount(recipient string) int64 {
	var count int64
	r.DB.Model(&notificationRow{}).
		Where("recipient = ? AND read_at IS NULL", recipient).Count(&count)
	return count
}

// MarkNotificationRead stamps read_at on one entry. The recipient filter
// is the ownership check: another account's notification is simply not
// found, so the endpoint answers 404 instead of leaking ids. Marking an
// already read entry answers it unchanged — the endpoint is idempotent.
func (r *NotificationsRepo) MarkNotificationRead(id, recipient string) (domain.Notification, bool) {
	now := time.Now().UTC()
	if err := r.DB.Model(&notificationRow{}).
		Where("id = ? AND recipient = ? AND read_at IS NULL", id, recipient).
		Updates(map[string]any{"read_at": now}).Error; err != nil {
		return domain.Notification{}, false
	}
	var row notificationRow
	if err := r.DB.Where("id = ? AND recipient = ?", id, recipient).First(&row).Error; err != nil {
		return domain.Notification{}, false
	}
	return notificationFromRow(row), true
}

func notificationFromRow(row notificationRow) domain.Notification {
	return domain.Notification{
		ID:          row.ID,
		Recipient:   row.Recipient,
		WorkOrderID: row.WorkOrderID,
		CommentID:   row.CommentID,
		ReadAt:      row.ReadAt,
		CreatedAt:   row.CreatedAt,
	}
}
