package httpapi

// The schedule rule surface (A5): the rules that generate work orders on a
// schedule, managed from the operations desk. Reading the registry answers
// to any caller, like the project registry; every move on a rule answers to
// a platform admin on a browser session. The MCP exit does not see these
// routes.

import (
	"strings"

	"looplite/internal/apperr"
	"looplite/internal/cronexpr"
	"looplite/internal/domain"
	"looplite/internal/repo"

	"github.com/gin-gonic/gin"
)

type scheduleHandlers struct {
	store *repo.Store
}

func newScheduleHandlers(store *repo.Store) *scheduleHandlers {
	return &scheduleHandlers{store: store}
}

// ruleJSON is the wire form of a rule. NextRun is left out while the rule is
// disabled or has no parsable expression: it is the stored moment the rule
// fires next, and there is none.
func ruleJSON(rule domain.ScheduleRule) gin.H {
	out := gin.H{
		"id": rule.ID, "name": rule.Name, "cron": rule.Cron, "enabled": rule.Enabled,
		"projectId": rule.ProjectID, "flowTemplateId": rule.FlowTemplateID,
		"title": rule.Title, "requirement": rule.Requirement, "acceptance": rule.Acceptance,
		"createdAt": rule.CreatedAt, "updatedAt": rule.UpdatedAt,
	}
	if !rule.NextRun.IsZero() {
		out["nextRun"] = rule.NextRun
	}
	if !rule.LastFiredAt.IsZero() {
		out["lastFiredAt"] = rule.LastFiredAt
	}
	return out
}

func (h *scheduleHandlers) list(c *gin.Context) {
	rules := h.store.ScheduleRules()
	out := make([]gin.H, 0, len(rules))
	for _, rule := range rules {
		out = append(out, ruleJSON(rule))
	}
	c.JSON(200, gin.H{"scheduleRules": out, "total": len(out)})
}

type scheduleRuleBody struct {
	Name           string                  `json:"name"`
	Cron           string                  `json:"cron"`
	ProjectID      string                  `json:"projectId"`
	FlowTemplateID string                  `json:"flowTemplateId"`
	Title          string                  `json:"title"`
	Requirement    string                  `json:"requirement"`
	Acceptance     []domain.AcceptanceItem `json:"acceptance"`
	Enabled        bool                    `json:"enabled"`
}

type scheduleRulePatch struct {
	Name           *string                  `json:"name"`
	Cron           *string                  `json:"cron"`
	ProjectID      *string                  `json:"projectId"`
	FlowTemplateID *string                  `json:"flowTemplateId"`
	Title          *string                  `json:"title"`
	Requirement    *string                  `json:"requirement"`
	Acceptance     *[]domain.AcceptanceItem `json:"acceptance"`
	Enabled        *bool                    `json:"enabled"`
}

func (h *scheduleHandlers) create(c *gin.Context) {
	var body scheduleRuleBody
	if !decodeJSON(c, &body) {
		return
	}
	rule, bad := h.checkedRule(c, domain.ScheduleRule{
		Name: body.Name, Cron: body.Cron, ProjectID: body.ProjectID,
		FlowTemplateID: body.FlowTemplateID, Title: body.Title,
		Requirement: body.Requirement, Acceptance: body.Acceptance,
		Enabled: body.Enabled,
	})
	if bad {
		return
	}
	rule.ID = repo.NewScheduleRuleID()
	if err := h.store.PutScheduleRule(rule); err != nil {
		failErr(c, err)
		return
	}
	saved, _ := h.store.ScheduleRule(rule.ID)
	c.JSON(201, gin.H{"rule": ruleJSON(saved)})
}

func (h *scheduleHandlers) patch(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	current, found := h.store.ScheduleRule(id)
	if !found {
		fail(c, apperr.Newf(apperr.NotFound, "schedule rule %q does not exist", id))
		return
	}
	var body scheduleRulePatch
	if !decodeJSON(c, &body) {
		return
	}
	// A field the body leaves out keeps its value; a field it sets is
	// replaced, an empty template id clearing the template.
	rule := current
	if body.Name != nil {
		rule.Name = *body.Name
	}
	if body.Cron != nil {
		rule.Cron = *body.Cron
	}
	if body.ProjectID != nil {
		rule.ProjectID = *body.ProjectID
	}
	if body.FlowTemplateID != nil {
		rule.FlowTemplateID = *body.FlowTemplateID
	}
	if body.Title != nil {
		rule.Title = *body.Title
	}
	if body.Requirement != nil {
		rule.Requirement = *body.Requirement
	}
	if body.Acceptance != nil {
		rule.Acceptance = *body.Acceptance
	}
	if body.Enabled != nil {
		rule.Enabled = *body.Enabled
	}
	rule, bad := h.checkedRule(c, rule)
	if bad {
		return
	}
	if err := h.store.PutScheduleRule(rule); err != nil {
		failErr(c, err)
		return
	}
	saved, _ := h.store.ScheduleRule(id)
	c.JSON(200, gin.H{"rule": ruleJSON(saved)})
}

func (h *scheduleHandlers) delete(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if _, found := h.store.ScheduleRule(id); !found {
		fail(c, apperr.Newf(apperr.NotFound, "schedule rule %q does not exist", id))
		return
	}
	if err := h.store.DeleteScheduleRule(id); err != nil {
		failErr(c, err)
		return
	}
	c.JSON(200, gin.H{"ok": true})
}

// checkedRule runs the doors a rule passes before it is stored: the bounded
// strings are refused here so both databases answer the same way, the
// expression has to parse, an enabled rule needs a schedule and a project
// and a title to build its order from, and the project and the template it
// names have to exist. The repo door checks the same things again; this is
// the one that names the mistake to the caller.
func (h *scheduleHandlers) checkedRule(c *gin.Context, rule domain.ScheduleRule) (domain.ScheduleRule, bool) {
	if refuseTooLongID(c, "name", strings.TrimSpace(rule.Name), domain.TitleWidth) ||
		refuseTooLongID(c, "cron", strings.TrimSpace(rule.Cron), domain.CronWidth) ||
		refuseTooLongID(c, "projectId", strings.TrimSpace(rule.ProjectID), domain.ProjectIDWidth) ||
		refuseTooLongID(c, "flowTemplateId", strings.TrimSpace(rule.FlowTemplateID), domain.FlowTemplateIDWidth) ||
		refuseTooLongID(c, "title", strings.TrimSpace(rule.Title), domain.TitleWidth) ||
		refuseTooLongAcceptance(c, rule.Acceptance) {
		return rule, true
	}
	rule.Name = strings.TrimSpace(rule.Name)
	rule.Cron = strings.TrimSpace(rule.Cron)
	rule.ProjectID = strings.TrimSpace(rule.ProjectID)
	rule.FlowTemplateID = strings.TrimSpace(rule.FlowTemplateID)
	rule.Title = strings.TrimSpace(rule.Title)
	if rule.Cron != "" {
		if _, err := cronexpr.Parse(rule.Cron); err != nil {
			fail(c, apperr.Newf(apperr.Invalid, "cron %q does not parse: %v", rule.Cron, err))
			return rule, true
		}
	}
	if rule.Enabled {
		if rule.Cron == "" {
			fail(c, apperr.New(apperr.Invalid, "an enabled rule needs a cron expression"))
			return rule, true
		}
		if rule.ProjectID == "" || rule.Title == "" {
			fail(c, apperr.New(apperr.Invalid, "an enabled rule needs a projectId and a title"))
			return rule, true
		}
	}
	if rule.ProjectID != "" {
		if _, found := h.store.Project(rule.ProjectID); !found {
			fail(c, apperr.Newf(apperr.NotFound, "project %q does not exist", rule.ProjectID))
			return rule, true
		}
	}
	if templateID := rule.FlowTemplateID; templateID != "" {
		if _, found := h.store.FlowTemplate(templateID); !found {
			fail(c, apperr.Newf(apperr.NotFound, "flow template %q does not exist", templateID))
			return rule, true
		}
	}
	return rule, false
}
