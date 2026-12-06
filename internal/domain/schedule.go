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
	// ProjectID is the project a generated work order belongs to.
	ProjectID string `json:"projectId,omitempty"`
	// FlowTemplateID names the template a generated work order follows. The
	// order then takes its acceptance conditions from the template; without
	// a template they come from Acceptance below.
	FlowTemplateID string `json:"flowTemplateId,omitempty"`
	// Title and Requirement describe the work order the rule generates.
	Title       string `json:"title,omitempty"`
	Requirement string `json:"requirement,omitempty"`
	// Acceptance holds the acceptance conditions of a generated work order
	// when the rule names no flow template.
	Acceptance []AcceptanceItem `json:"acceptance,omitempty"`
	// NextRun is the stored moment the rule fires next. It is advanced when
	// the rule fires and empty while the rule is disabled.
	NextRun time.Time `json:"nextRun,omitempty"`
	// LastFiredAt is the moment the rule last generated a work order. The
	// cooldown spaces consecutive fires (ScheduleCooldown); a skipped
	// occurrence does not touch it.
	LastFiredAt time.Time `json:"lastFiredAt,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}
