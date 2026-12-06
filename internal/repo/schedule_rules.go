package repo

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"looplite/internal/cronexpr"
	"looplite/internal/domain"
	"looplite/internal/workflow"
)

// ScheduleRulesRepo owns the rules that generate work orders on a schedule.
// The platform fires the rule; it never runs the work the work order asks for.
//
// The repo collaborates with the flow template and work order domains through
// explicit pointers, wired in newStore.
type ScheduleRulesRepo struct {
	*deps
	flows    *FlowTemplatesRepo
	orders   *WorkOrdersRepo
	projects *ProjectsRepo
}

// PutScheduleRule writes a schedule rule. The rule is checked at the door: a
// rule that can never fire — an unparsable expression, an enabled rule with
// no project or title to build the order from, a template that does not
// exist — is refused, not stored.
func (r *ScheduleRulesRepo) PutScheduleRule(rule domain.ScheduleRule) error {
	id := strings.TrimSpace(rule.ID)
	if id == "" {
		return errors.New("schedule rule id is required")
	}
	expression := strings.TrimSpace(rule.Cron)
	if expression != "" {
		if _, err := cronexpr.Parse(expression); err != nil {
			return fmt.Errorf("schedule rule %s: %w", id, err)
		}
	}
	if rule.Enabled && expression != "" {
		if strings.TrimSpace(rule.ProjectID) == "" || strings.TrimSpace(rule.Title) == "" {
			return fmt.Errorf("schedule rule %s: an enabled rule needs a projectId and a title", id)
		}
		if projectID := strings.TrimSpace(rule.ProjectID); projectID != "" {
			if _, found := r.projects.Project(projectID); !found {
				return fmt.Errorf("schedule rule %s: project %q does not exist", id, projectID)
			}
		}
		if templateID := strings.TrimSpace(rule.FlowTemplateID); templateID != "" {
			if _, found := r.flows.FlowTemplate(templateID); !found {
				return fmt.Errorf("schedule rule %s: flow template %q does not exist", id, templateID)
			}
		}
	}
	now := time.Now().UTC()
	if rule.CreatedAt.IsZero() {
		rule.CreatedAt = now
	}
	rule.UpdatedAt = now
	var nextRun *time.Time
	if rule.Enabled && expression != "" {
		next, err := cronexpr.Next(expression, now)
		if err != nil {
			return fmt.Errorf("schedule rule %s: %w", id, err)
		}
		nextRun = timePtr(next)
	}
	return upsert(r.DB, "schedule_rules", map[string]any{
		"id": id, "name": rule.Name, "cron": expression, "enabled": rule.Enabled,
		"project_id": strings.TrimSpace(rule.ProjectID), "flow_template_id": rule.FlowTemplateID,
		"title": rule.Title, "requirement": rule.Requirement,
		"acceptance": jsonBytes(rule.Acceptance), "next_run": nextRun,
		"created_at": r.preserveRuleCreatedAt(id, rule.CreatedAt),
		"updated_at": timePtr(rule.UpdatedAt),
	})
}

// NewScheduleRuleID mints the id of a schedule rule: the same shape the
// collaboration ids wear, under the rule kind.
func NewScheduleRuleID() string { return newCollabID("rule") }

// DeleteScheduleRule removes a rule. The work orders it already generated
// stay: the rule is configuration, not history.
func (r *ScheduleRulesRepo) DeleteScheduleRule(id string) error {
	return r.DB.Where("id = ?", strings.TrimSpace(id)).Delete(&scheduleRuleRow{}).Error
}

// ScheduleRule returns the rule with the given id.
func (r *ScheduleRulesRepo) ScheduleRule(id string) (domain.ScheduleRule, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return domain.ScheduleRule{}, false
	}
	var row scheduleRuleRow
	if err := r.DB.Where("id = ?", id).Take(&row).Error; err != nil {
		return domain.ScheduleRule{}, false
	}
	return scheduleRuleFromRow(row), true
}

// ScheduleRules returns every rule, ordered by name.
func (r *ScheduleRulesRepo) ScheduleRules() []domain.ScheduleRule {
	var rows []scheduleRuleRow
	if err := r.DB.Order("name ASC").Find(&rows).Error; err != nil {
		return []domain.ScheduleRule{}
	}
	out := make([]domain.ScheduleRule, 0, len(rows))
	for _, row := range rows {
		out = append(out, scheduleRuleFromRow(row))
	}
	return out
}

// DueScheduleRules returns the enabled rules whose stored next run lies at or
// before the given moment.
func (r *ScheduleRulesRepo) DueScheduleRules(now time.Time) []domain.ScheduleRule {
	var rows []scheduleRuleRow
	if err := r.DB.Where("enabled = ? AND next_run IS NOT NULL AND next_run <= ?", true, now).
		Order("next_run ASC").Find(&rows).Error; err != nil {
		return []domain.ScheduleRule{}
	}
	out := make([]domain.ScheduleRule, 0, len(rows))
	for _, row := range rows {
		out = append(out, scheduleRuleFromRow(row))
	}
	return out
}

// FireDueScheduleRules fires every rule due at the given moment: each fire
// generates one work order in the requirement pool, open and claimable, and
// advances the rule to its next occurrence (D19). A rule whose order cannot
// be built — its template was deleted, say — still advances, so a broken
// rule does not fire on every tick; the error is reported to the caller.
func (r *ScheduleRulesRepo) FireDueScheduleRules(now time.Time) ([]domain.WorkOrder, []error) {
	var fired []domain.WorkOrder
	var problems []error
	for _, rule := range r.DueScheduleRules(now) {
		order, err := r.fire(rule, now)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		fired = append(fired, order)
	}
	return fired, problems
}

// fire generates the work order of one due rule and advances the rule. The
// advance is guarded by the occurrence being fired, so an occurrence fires at
// most once even when two ticks race.
func (r *ScheduleRulesRepo) fire(rule domain.ScheduleRule, now time.Time) (domain.WorkOrder, error) {
	next, err := cronexpr.Next(rule.Cron, now)
	if err != nil {
		return domain.WorkOrder{}, fmt.Errorf("schedule rule %s: %w", rule.ID, err)
	}
	order, buildErr := r.buildRuleOrder(rule)
	// The occurrence is consumed either way: a rule that cannot build its
	// order skips this occurrence instead of firing on every tick.
	advanced := r.DB.Model(&scheduleRuleRow{}).
		Where("id = ? AND next_run = ?", rule.ID, rule.NextRun).
		Update("next_run", next)
	if advanced.Error != nil {
		return domain.WorkOrder{}, fmt.Errorf("schedule rule %s: advance: %w", rule.ID, advanced.Error)
	}
	if buildErr != nil {
		return domain.WorkOrder{}, buildErr
	}
	if advanced.RowsAffected == 0 {
		// Another tick fired this occurrence first.
		return domain.WorkOrder{}, nil
	}
	if err := r.orders.PutWorkOrder(order); err != nil {
		return domain.WorkOrder{}, fmt.Errorf("schedule rule %s: %w", rule.ID, err)
	}
	return order, nil
}

// buildRuleOrder assembles the work order of a rule. With a flow template the
// order locks the current template version and takes the union of the
// template's node-level acceptance conditions, exactly like an order a human
// opens; without one it takes the conditions the rule declares. The resource
// versions lock when the generated order is claimed, like every other order
// (D23).
func (r *ScheduleRulesRepo) buildRuleOrder(rule domain.ScheduleRule) (domain.WorkOrder, error) {
	order := domain.WorkOrder{
		ID:          NewWorkOrderID(),
		ProjectID:   strings.TrimSpace(rule.ProjectID),
		Title:       strings.TrimSpace(rule.Title),
		Requirement: rule.Requirement,
		Acceptance:  rule.Acceptance,
		Status:      domain.WorkOrderOpen,
		Version:     1,
	}
	if order.ProjectID == "" || order.Title == "" {
		return domain.WorkOrder{}, fmt.Errorf("schedule rule %s: a generated order needs a projectId and a title", rule.ID)
	}
	if templateID := strings.TrimSpace(rule.FlowTemplateID); templateID != "" {
		def, found := r.flows.FlowTemplate(templateID)
		if !found {
			return domain.WorkOrder{}, fmt.Errorf("schedule rule %s: flow template %q does not exist", rule.ID, templateID)
		}
		entry, err := workflow.EntryNode(def)
		if err != nil {
			return domain.WorkOrder{}, fmt.Errorf("schedule rule %s: %w", rule.ID, err)
		}
		acceptance, err := workflow.FlowAcceptance(def)
		if err != nil {
			return domain.WorkOrder{}, fmt.Errorf("schedule rule %s: %w", rule.ID, err)
		}
		order.FlowTemplateID = def.ID
		order.FlowTemplateVersion = def.Version
		order.FlowNodeID = entry.ID
		order.Acceptance = acceptance
	}
	order.Number = r.orders.NextWorkOrderNumber(order.ProjectID)
	return order, nil
}

// preserveRuleCreatedAt keeps the moment a rule was created, even when the
// writer does not know it.
func (r *ScheduleRulesRepo) preserveRuleCreatedAt(id string, fallback time.Time) *time.Time {
	var row scheduleRuleRow
	if err := r.DB.Select("created_at").Where("id = ?", id).Take(&row).Error; err == nil && row.Created != nil {
		return row.Created
	}
	return timePtr(fallback)
}

// scheduleRuleFromRow maps a schedule_rules row onto the domain entity.
func scheduleRuleFromRow(row scheduleRuleRow) domain.ScheduleRule {
	rule := domain.ScheduleRule{
		ID: row.ID, Name: row.Name, Cron: row.Cron, Enabled: row.Enabled,
		ProjectID: row.ProjectID, FlowTemplateID: row.FlowTemplateID,
		Title: row.Title, Requirement: row.Requirement,
	}
	if len(row.Acceptance) > 0 {
		_ = jsonUnmarshal(row.Acceptance, &rule.Acceptance)
	}
	if row.NextRun != nil {
		rule.NextRun = *row.NextRun
	}
	if row.Created != nil {
		rule.CreatedAt = *row.Created
	}
	if row.Updated != nil {
		rule.UpdatedAt = *row.Updated
	}
	return rule
}
