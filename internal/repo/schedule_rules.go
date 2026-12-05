package repo

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"looplite/internal/cronexpr"
	"looplite/internal/domain"
)

// ScheduleRulesRepo owns the rules that generate work orders on a schedule.
// The platform fires the rule; it never runs the work the work order asks for.
type ScheduleRulesRepo struct {
	*deps
}

// PutScheduleRule writes a schedule rule. The expression is parsed before the
// rule is stored: a rule that can never fire is refused at the door.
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
	now := time.Now().UTC()
	if rule.CreatedAt.IsZero() {
		rule.CreatedAt = now
	}
	rule.UpdatedAt = now
	return upsert(r.DB, "schedule_rules", map[string]any{
		"id": id, "name": rule.Name, "cron": expression, "enabled": rule.Enabled,
		"flow_template_id": rule.FlowTemplateID, "title": rule.Title,
		"requirement": rule.Requirement,
		"created_at":  r.preserveRuleCreatedAt(id, rule.CreatedAt),
		"updated_at":  timePtr(rule.UpdatedAt),
	})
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

// ScheduleRules returns every rule, ordered by name. The moment a rule fires
// next is part of the answer, so the caller does not have to read the
// expression again.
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

// preserveRuleCreatedAt keeps the moment a rule was created, even when the
// writer does not know it.
func (r *ScheduleRulesRepo) preserveRuleCreatedAt(id string, fallback time.Time) *time.Time {
	var row scheduleRuleRow
	if err := r.DB.Select("created_at").Where("id = ?", id).Take(&row).Error; err == nil && row.Created != nil {
		return row.Created
	}
	return timePtr(fallback)
}

// scheduleRuleFromRow maps a schedule_rules row onto the domain entity and
// computes the next moment the rule fires.
func scheduleRuleFromRow(row scheduleRuleRow) domain.ScheduleRule {
	rule := domain.ScheduleRule{
		ID: row.ID, Name: row.Name, Cron: row.Cron, Enabled: row.Enabled,
		FlowTemplateID: row.FlowTemplateID, Title: row.Title, Requirement: row.Requirement,
	}
	if row.Created != nil {
		rule.CreatedAt = *row.Created
	}
	if row.Updated != nil {
		rule.UpdatedAt = *row.Updated
	}
	if rule.Enabled && strings.TrimSpace(rule.Cron) != "" {
		if next, err := cronexpr.Next(rule.Cron, time.Now().UTC()); err == nil {
			rule.NextRun = next
		}
	}
	return rule
}
