package repo

import (
	"errors"
	"strings"
	"time"

	"looplite/internal/domain"
)

// ProjectsRepo owns the projects the work orders belong to (A5). A project
// is the delivery unit of the platform: the board filters on it, the
// schedule rules generate into it, and every new work order names one.
type ProjectsRepo struct {
	*deps
}

// PutProject writes a project. The write is checked at the door: a project
// without an id or a name is refused, not stored. An existing project keeps
// its creation moment; the id is fixed at birth, the name and the
// description may change.
func (r *ProjectsRepo) PutProject(project domain.Project) error {
	id := strings.TrimSpace(project.ID)
	if id == "" {
		return errors.New("project id is required")
	}
	if strings.TrimSpace(project.Name) == "" {
		return errors.New("project name is required")
	}
	now := time.Now().UTC()
	if project.CreatedAt.IsZero() {
		project.CreatedAt = now
	}
	project.UpdatedAt = now
	return upsert(r.DB, "projects", map[string]any{
		"id":          id,
		"name":        strings.TrimSpace(project.Name),
		"description": project.Description,
		"created_at":  r.preserveProjectCreatedAt(id, project.CreatedAt),
		"updated_at":  timePtr(now),
	})
}

// Project returns the project with the given id.
func (r *ProjectsRepo) Project(id string) (domain.Project, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return domain.Project{}, false
	}
	var row projectRow
	if err := r.DB.Where("id = ?", id).Take(&row).Error; err != nil {
		return domain.Project{}, false
	}
	return projectFromRow(row), true
}

// Projects returns every project, ordered by name.
func (r *ProjectsRepo) Projects() []domain.Project {
	var rows []projectRow
	if err := r.DB.Order("name ASC").Find(&rows).Error; err != nil {
		return []domain.Project{}
	}
	out := make([]domain.Project, 0, len(rows))
	for _, row := range rows {
		out = append(out, projectFromRow(row))
	}
	return out
}

// preserveProjectCreatedAt keeps the moment a project was created, even
// when the writer does not know it.
func (r *ProjectsRepo) preserveProjectCreatedAt(id string, fallback time.Time) *time.Time {
	var row projectRow
	if err := r.DB.Select("created_at").Where("id = ?", id).Take(&row).Error; err == nil && row.Created != nil {
		return row.Created
	}
	return timePtr(fallback)
}

// projectFromRow maps a projects row onto the domain entity.
func projectFromRow(row projectRow) domain.Project {
	project := domain.Project{ID: row.ID, Name: row.Name, Description: row.Description}
	if row.Created != nil {
		project.CreatedAt = *row.Created
	}
	if row.Updated != nil {
		project.UpdatedAt = *row.Updated
	}
	return project
}
