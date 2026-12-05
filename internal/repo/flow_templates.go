package repo

import (
	"fmt"
	"strings"
	"time"

	"looplite/internal/domain"
	"looplite/internal/workflow"

	"gorm.io/gorm"
)

// FlowTemplatesRepo owns the flow templates: the versioned definitions of the
// flows a work order runs through. Publishing adds a version; the versions of
// the past stay readable, so an order that locked one (D26) never sees its
// baseline drift.
type FlowTemplatesRepo struct {
	*deps
	// orders is injected by newStore: the self-optimization loop reads the
	// timeline of completed orders to judge its proposals.
	orders *WorkOrdersRepo
}

// PublishFlowTemplate validates a template and stores it as the next version
// of its id. The new version becomes the current one; the versions before it
// stay readable.
func (r *FlowTemplatesRepo) PublishFlowTemplate(def domain.WorkflowDefinition, publisher string) (domain.WorkflowDefinition, error) {
	def.ID = strings.TrimSpace(def.ID)
	if err := workflow.ValidateTemplate(def); err != nil {
		return domain.WorkflowDefinition{}, err
	}
	now := time.Now().UTC()
	var published domain.WorkflowDefinition
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		published, err = publishTemplateTx(tx, def, publisher, now)
		return err
	})
	if err != nil {
		return domain.WorkflowDefinition{}, err
	}
	return published, nil
}

// publishTemplateTx is the version step every publish runs inside its
// caller's transaction: the proposal effect path publishes and records in
// one commit, the plain publish brings its own.
func publishTemplateTx(tx *gorm.DB, def domain.WorkflowDefinition, publisher string, now time.Time) (domain.WorkflowDefinition, error) {
	var latest int
	if err := tx.Model(&flowTemplateVersionRow{}).
		Where("template_id = ?", def.ID).
		Select("COALESCE(MAX(version), 0)").Scan(&latest).Error; err != nil {
		return domain.WorkflowDefinition{}, err
	}
	def.Version = latest + 1
	def.Status = "published"
	if def.CreatedAt.IsZero() {
		def.CreatedAt = now
	}
	def.UpdatedAt = now
	if err := tx.Model(&flowTemplateVersionRow{}).
		Where("template_id = ? AND current = ?", def.ID, true).
		Update("current", false).Error; err != nil {
		return domain.WorkflowDefinition{}, err
	}
	if err := tx.Create(&flowTemplateVersionRow{
		TemplateID: def.ID, Version: def.Version, Name: def.Name,
		Current: true, Payload: string(jsonBytes(def)),
		PublishedBy: strings.TrimSpace(publisher), Created: timePtr(now),
	}).Error; err != nil {
		return domain.WorkflowDefinition{}, err
	}
	return def, nil
}

// RollbackFlowTemplateTo moves the current pointer back to one stored
// version. Versions are content that stays; a rollback is a pointer move,
// not a new publish.
func (r *FlowTemplatesRepo) RollbackFlowTemplateTo(templateID string, version int) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		return rollbackTemplateTx(tx, strings.TrimSpace(templateID), version)
	})
}

func rollbackTemplateTx(tx *gorm.DB, templateID string, version int) error {
	if err := tx.Model(&flowTemplateVersionRow{}).
		Where("template_id = ? AND current = ?", templateID, true).
		Update("current", false).Error; err != nil {
		return err
	}
	result := tx.Model(&flowTemplateVersionRow{}).
		Where("template_id = ? AND version = ?", templateID, version).
		Update("current", true)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("template %s has no version %d", templateID, version)
	}
	return nil
}

// FlowTemplate returns the current version of a template.
func (r *FlowTemplatesRepo) FlowTemplate(id string) (domain.WorkflowDefinition, bool) {
	var row flowTemplateVersionRow
	if err := r.DB.Where("template_id = ? AND current = ?", strings.TrimSpace(id), true).
		Take(&row).Error; err != nil {
		return domain.WorkflowDefinition{}, false
	}
	return flowTemplateFromRow(row)
}

// FlowTemplateAt returns one version of a template, the one a work order
// locked at creation.
func (r *FlowTemplatesRepo) FlowTemplateAt(id string, version int) (domain.WorkflowDefinition, bool) {
	var row flowTemplateVersionRow
	if err := r.DB.Where("template_id = ? AND version = ?", strings.TrimSpace(id), version).
		Take(&row).Error; err != nil {
		return domain.WorkflowDefinition{}, false
	}
	return flowTemplateFromRow(row)
}

// FlowTemplates returns the current version of every template, ordered by id.
func (r *FlowTemplatesRepo) FlowTemplates() []domain.WorkflowDefinition {
	var rows []flowTemplateVersionRow
	if err := r.DB.Where("current = ?", true).Order("template_id ASC").Find(&rows).Error; err != nil {
		return []domain.WorkflowDefinition{}
	}
	out := make([]domain.WorkflowDefinition, 0, len(rows))
	for _, row := range rows {
		if def, ok := flowTemplateFromRow(row); ok {
			out = append(out, def)
		}
	}
	return out
}

// FlowTemplateVersions returns every version of a template, newest first.
func (r *FlowTemplatesRepo) FlowTemplateVersions(id string) []domain.WorkflowDefinition {
	var rows []flowTemplateVersionRow
	if err := r.DB.Where("template_id = ?", strings.TrimSpace(id)).
		Order("version DESC").Find(&rows).Error; err != nil {
		return []domain.WorkflowDefinition{}
	}
	out := make([]domain.WorkflowDefinition, 0, len(rows))
	for _, row := range rows {
		if def, ok := flowTemplateFromRow(row); ok {
			out = append(out, def)
		}
	}
	return out
}

// flowTemplateFromRow decodes the payload of a template version. The version
// and timestamps of the row win over whatever the payload carries, so a row
// never lies about which version it is.
func flowTemplateFromRow(row flowTemplateVersionRow) (domain.WorkflowDefinition, bool) {
	var def domain.WorkflowDefinition
	if err := jsonUnmarshal([]byte(row.Payload), &def); err != nil {
		return domain.WorkflowDefinition{}, false
	}
	def.ID = row.TemplateID
	def.Version = row.Version
	if row.Created != nil {
		def.UpdatedAt = *row.Created
	}
	return def, true
}
