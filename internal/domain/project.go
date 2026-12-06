package domain

import "time"

// Project is the delivery unit a work order belongs to (A5). The board
// filters on it, the schedule rules generate into it, and every new work
// order names one. The id is chosen by the platform admin who opens the
// project and never changes; the name is the human-readable label. Work
// orders that existed before the registry keep their free string projectId.
type Project struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}
