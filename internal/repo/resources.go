package repo

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"looplite/internal/domain"

	"gorm.io/gorm"
)

// ResourcesRepo owns the resource repository: CLI configuration fragments,
// skills and MCP server definitions. The platform stores, versions and hands
// them out; it never installs or runs them (D32).
type ResourcesRepo struct {
	*deps
}

// ErrResourceNotFound reports that a resource or a version of it does not
// exist.
var ErrResourceNotFound = errors.New("resource not found")

// PublishResource stores a resource as the next version of its (type, id).
// The new version becomes the current one; the versions before it stay
// readable, so a work order that locked one (D23) keeps its baseline. The
// probe result of an MCP server definition is stored with the version.
func (r *ResourcesRepo) PublishResource(v domain.ResourceVersion, publisher string) (domain.ResourceVersion, error) {
	v.Type = strings.TrimSpace(v.Type)
	v.ID = strings.TrimSpace(v.ID)
	switch v.Type {
	case domain.ResourceTypeCLIConfig, domain.ResourceTypeSkill, domain.ResourceTypeMCPServer:
	default:
		return domain.ResourceVersion{}, fmt.Errorf("unknown resource type %q", v.Type)
	}
	if v.ID == "" {
		return domain.ResourceVersion{}, errors.New("resource id is required")
	}
	if v.Content == nil {
		return domain.ResourceVersion{}, fmt.Errorf("resource %s/%s has no content", v.Type, v.ID)
	}
	if v.ProbeResult != nil && v.Type != domain.ResourceTypeMCPServer {
		return domain.ResourceVersion{}, fmt.Errorf("only an mcp_server resource carries a probe result, not %s", v.Type)
	}
	now := time.Now().UTC()
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var latest int
		if err := tx.Model(&resourceVersionRow{}).
			Where("type = ? AND resource_id = ?", v.Type, v.ID).
			Select("COALESCE(MAX(version), 0)").Scan(&latest).Error; err != nil {
			return err
		}
		v.Version = latest + 1
		v.Current = true
		v.PublishedAt = now
		if err := tx.Model(&resourceVersionRow{}).
			Where("type = ? AND resource_id = ? AND current = ?", v.Type, v.ID, true).
			Update("current", false).Error; err != nil {
			return err
		}
		row := resourceVersionRow{
			Type: v.Type, ResourceID: v.ID, Version: v.Version, Current: true,
			Content: string(jsonBytes(v.Content)), PublishedBy: strings.TrimSpace(publisher),
			Created: timePtr(now),
		}
		if v.ProbeResult != nil {
			row.ProbeResult = string(jsonBytes(v.ProbeResult))
		}
		return tx.Create(&row).Error
	})
	if err != nil {
		return domain.ResourceVersion{}, err
	}
	return v, nil
}

// Resource returns the current version of a resource.
func (r *ResourcesRepo) Resource(resourceType, id string) (domain.ResourceVersion, bool) {
	var row resourceVersionRow
	if err := r.DB.Where("type = ? AND resource_id = ? AND current = ?",
		strings.TrimSpace(resourceType), strings.TrimSpace(id), true).Take(&row).Error; err != nil {
		return domain.ResourceVersion{}, false
	}
	return resourceFromRow(row), true
}

// ResourceAt returns one version of a resource, the one a work order locked
// at claim time.
func (r *ResourcesRepo) ResourceAt(resourceType, id string, version int) (domain.ResourceVersion, bool) {
	var row resourceVersionRow
	if err := r.DB.Where("type = ? AND resource_id = ? AND version = ?",
		strings.TrimSpace(resourceType), strings.TrimSpace(id), version).Take(&row).Error; err != nil {
		return domain.ResourceVersion{}, false
	}
	return resourceFromRow(row), true
}

// Resources returns the current version of every resource, optionally of one
// type only, ordered by type and id.
func (r *ResourcesRepo) Resources(resourceType string) []domain.ResourceVersion {
	query := r.DB.Where("current = ?", true)
	if resourceType = strings.TrimSpace(resourceType); resourceType != "" {
		query = query.Where("type = ?", resourceType)
	}
	var rows []resourceVersionRow
	if err := query.Order("type ASC, resource_id ASC").Find(&rows).Error; err != nil {
		return []domain.ResourceVersion{}
	}
	out := make([]domain.ResourceVersion, 0, len(rows))
	for _, row := range rows {
		out = append(out, resourceFromRow(row))
	}
	return out
}

// ResourceVersions returns every version of a resource, newest first.
func (r *ResourcesRepo) ResourceVersions(resourceType, id string) []domain.ResourceVersion {
	var rows []resourceVersionRow
	if err := r.DB.Where("type = ? AND resource_id = ?", strings.TrimSpace(resourceType), strings.TrimSpace(id)).
		Order("version DESC").Find(&rows).Error; err != nil {
		return []domain.ResourceVersion{}
	}
	out := make([]domain.ResourceVersion, 0, len(rows))
	for _, row := range rows {
		out = append(out, resourceFromRow(row))
	}
	return out
}

// ResolveCurrentVersion resolves a resource to the version a new claim locks
// in. Its signature is the resolver the flow domain asks for when it builds
// the claim snapshot.
func (r *ResourcesRepo) ResolveCurrentVersion(resourceType, id string) (int, bool) {
	resource, found := r.Resource(resourceType, id)
	if !found {
		return 0, false
	}
	return resource.Version, true
}

// resourceFromRow maps a resource_versions row onto the domain entity.
func resourceFromRow(row resourceVersionRow) domain.ResourceVersion {
	resource := domain.ResourceVersion{
		Type: row.Type, ID: row.ResourceID, Version: row.Version, Current: row.Current,
	}
	if row.Created != nil {
		resource.PublishedAt = *row.Created
	}
	_ = jsonUnmarshal([]byte(row.Content), &resource.Content)
	if row.ProbeResult != "" {
		var probe domain.MCPProbeResult
		if jsonUnmarshal([]byte(row.ProbeResult), &probe) == nil {
			resource.ProbeResult = &probe
		}
	}
	return resource
}
