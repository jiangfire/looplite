package domain

import "time"

// ScheduleRule generates work orders on a schedule. The platform fires the
// rule; it never runs the work the work order asks for.
type ScheduleRule struct {
	ID string `json:"id"`
	// Name is what the operator calls the rule.
	Name string `json:"name"`
	// Cron is the schedule in the five-field cron syntax: minute, hour, day
	// of month, month, day of week. An empty rule is disabled.
	Cron string `json:"cron"`
	// Enabled says whether the rule fires at all.
	Enabled bool `json:"enabled"`
	// FlowTemplateID names the template a generated work order follows.
	FlowTemplateID string `json:"flowTemplateId,omitempty"`
	// Title and Requirement describe the work order the rule generates.
	Title       string `json:"title,omitempty"`
	Requirement string `json:"requirement,omitempty"`
	// NextRun is the next moment the rule fires. It is empty while the rule
	// is disabled.
	NextRun   time.Time `json:"nextRun,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
