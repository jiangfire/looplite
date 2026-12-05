package repo

import (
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
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var latest int
		if err := tx.Model(&flowTemplateVersionRow{}).
			Where("template_id = ?", def.ID).
			Select("COALESCE(MAX(version), 0)").Scan(&latest).Error; err != nil {
			return err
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
			return err
		}
		return tx.Create(&flowTemplateVersionRow{
			TemplateID: def.ID, Version: def.Version, Name: def.Name,
			Current: true, Payload: string(jsonBytes(def)),
			PublishedBy: strings.TrimSpace(publisher), Created: timePtr(now),
		}).Error
	})
	if err != nil {
		return domain.WorkflowDefinition{}, err
	}
	return def, nil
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
