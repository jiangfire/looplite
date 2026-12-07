package domain

import "time"

// Notification is one entry of the @mention inbox (A-MENTIONS). The store
// mints notifications inside the comment write path — nobody creates them
// through an API — so the only caller-facing string is the recipient
// login, which reuses the account-name width.
type Notification struct {
	ID          string `json:"id"`
	Recipient   string `json:"recipient"`
	WorkOrderID string `json:"workOrderId"`
	CommentID   string `json:"commentId"`
	// ReadAt stays nil until the recipient marks the entry read through
	// the explicit endpoint; listing never mutates it.
	ReadAt    *time.Time `json:"readAt,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
}
