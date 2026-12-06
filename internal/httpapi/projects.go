package httpapi

// The project routes (A5): the registry the work orders reference. Opening
// and renaming a project is an operations-desk action — a platform admin on
// a browser session; the list answers to any caller, because both sides need
// the registry to name a project correctly.
//
// Exit note (A5 evidence): these routes are HTTP-only. They are not in
// application.PublicOperations(), so neither the MCP exit nor the CLI offers
// them — account and project management is never published to agents.

import (
	"net/http"
	"strings"

	"looplite/internal/apperr"
	"looplite/internal/domain"
	"looplite/internal/repo"

	"github.com/gin-gonic/gin"
)

// projectsHandlers serves the project domain.
type projectsHandlers struct {
	store *repo.Store
}

func newProjectsHandlers(store *repo.Store) *projectsHandlers {
	return &projectsHandlers{store: store}
}

// list answers the project registry.
func (h *projectsHandlers) list(c *gin.Context) {
	projects := h.store.Projects()
	c.JSON(http.StatusOK, gin.H{"projects": projects, "total": len(projects)})
}

// create opens a project. The id is chosen here and never changes; the name
// and the description may be edited later.
func (h *projectsHandlers) create(c *gin.Context) {
	var body struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if !decodeJSON(c, &body) {
		return
	}
	id := strings.TrimSpace(body.ID)
	name := strings.TrimSpace(body.Name)
	// The strings the caller gives are refused here, so both databases
	// answer the same way (see id_limits.go).
	if refuseTooLongID(c, "projectId", id, domain.ProjectIDWidth) ||
		refuseTooLongID(c, "name", name, domain.TitleWidth) {
		return
	}
	if id == "" || name == "" {
		fail(c, apperr.New(apperr.Invalid, "projectId and name are required"))
		return
	}
	if _, exists := h.store.Project(id); exists {
		fail(c, apperr.Newf(apperr.Conflict, "project %q already exists", id))
		return
	}
	project := domain.Project{ID: id, Name: name, Description: body.Description}
	if err := h.store.PutProject(project); err != nil {
		failErr(c, err)
		return
	}
	// Answer with the stored row, timestamps and all (the caller's copy
	// carries zero times).
	saved, _ := h.store.Project(id)
	c.JSON(http.StatusCreated, gin.H{"project": saved})
}

// patch renames a project or rewrites its description. The id is fixed at
// birth; an absent description leaves it as it is, an empty one clears it.
func (h *projectsHandlers) patch(c *gin.Context) {
	var body struct {
		Name        string  `json:"name"`
		Description *string `json:"description"`
	}
	if !decodeJSON(c, &body) {
		return
	}
	project, found := h.store.Project(c.Param("id"))
	if !found {
		fail(c, apperr.Newf(apperr.NotFound, "project %q does not exist", c.Param("id")))
		return
	}
	if name := strings.TrimSpace(body.Name); name != "" {
		if refuseTooLongID(c, "name", name, domain.TitleWidth) {
			return
		}
		project.Name = name
	}
	if body.Description != nil {
		project.Description = *body.Description
	}
	if err := h.store.PutProject(project); err != nil {
		failErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"project": project})
}
