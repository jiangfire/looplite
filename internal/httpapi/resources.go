package httpapi

// The resource repository routes: the catalog the agents read and the
// publishing the humans do. The platform stores and hands out; it never
// installs or runs what it stores (D32).

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"looplite/internal/apperr"
	"looplite/internal/domain"
	"looplite/internal/mcpclient"
	"looplite/internal/repo"

	"github.com/gin-gonic/gin"
)

// resourcesHandlers serves the resource repository.
type resourcesHandlers struct {
	store *repo.Store
}

func newResourcesHandlers(store *repo.Store) *resourcesHandlers {
	return &resourcesHandlers{store: store}
}

// probeMCPServer connects to the server definition, handshakes and lists its
// tools (D14): the probe proves the definition answers, it never calls a tool.
func probeMCPServer(ctx context.Context, url string) domain.MCPProbeResult {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	tools, err := mcpclient.New(url, nil).ListToolsContext(ctx)
	now := time.Now().UTC()
	if err != nil {
		return domain.MCPProbeResult{OK: false, Detail: err.Error(), ProbedAt: now}
	}
	return domain.MCPProbeResult{
		OK: true, ToolCount: len(tools), ProbedAt: now,
		Detail: "handshake ok, " + strconv.Itoa(len(tools)) + " tools",
	}
}

// list answers the resource catalog. With an id it returns every version of
// that resource; with a version too, exactly that one; without an id, the
// current version of every resource, optionally of one type.
func (h *resourcesHandlers) list(c *gin.Context) {
	h.query(c, c.Query("type"), c.Query("id"), c.Query("version"))
}

// get answers one resource, the current version unless a version is pinned.
func (h *resourcesHandlers) get(c *gin.Context) {
	h.query(c, c.Param("type"), c.Param("id"), c.Query("version"))
}

// query is the shared body of the catalog routes.
func (h *resourcesHandlers) query(c *gin.Context, resourceType, id, rawVersion string) {
	resourceType = strings.TrimSpace(resourceType)
	id = strings.TrimSpace(id)
	if rawVersion = strings.TrimSpace(rawVersion); rawVersion != "" {
		if id == "" {
			fail(c, apperr.New(apperr.Invalid, "a version filter needs a resource id"))
			return
		}
		version, err := strconv.Atoi(rawVersion)
		if err != nil || version <= 0 {
			fail(c, apperr.New(apperr.Invalid, "version must be a positive integer"))
			return
		}
		resource, found := h.store.ResourceAt(resourceType, id, version)
		if !found {
			fail(c, apperr.Newf(apperr.NotFound, "resource %s/%s has no version %d", resourceType, id, version))
			return
		}
		c.JSON(http.StatusOK, gin.H{"resources": []domain.ResourceVersion{resource}, "total": 1})
		return
	}
	if id != "" {
		versions := h.store.ResourceVersions(resourceType, id)
		if len(versions) == 0 {
			fail(c, apperr.Newf(apperr.NotFound, "resource %s/%s does not exist", resourceType, id))
			return
		}
		c.JSON(http.StatusOK, gin.H{"resources": versions, "total": len(versions)})
		return
	}
	resources := h.store.Resources(resourceType)
	c.JSON(http.StatusOK, gin.H{"resources": resources, "total": len(resources)})
}

// publish stores a resource as the next version of its (type, id). An MCP
// server definition with a url is probed before it is stored, so the catalog
// says whether the definition answers; a stdio definition is handed out, not
// probed — the platform never runs what it stores.
func (h *resourcesHandlers) publish(c *gin.Context) {
	who := mustCaller(c)
	var body struct {
		Type    string `json:"type"`
		ID      string `json:"id"`
		Content any    `json:"content"`
	}
	if !decodeJSON(c, &body) {
		return
	}
	// The id of a resource is bounded by the column it lands in: a value that
	// does not fit is refused here, so both databases answer the same way
	// (see id_limits.go).
	if refuseTooLongID(c, "id", strings.TrimSpace(body.ID), domain.ResourceIDWidth) {
		return
	}
	resource := domain.ResourceVersion{
		Type: strings.TrimSpace(body.Type), ID: strings.TrimSpace(body.ID), Content: body.Content,
	}
	if resource.Type == domain.ResourceTypeMCPServer {
		if url := mcpServerURL(body.Content); url != "" {
			result := probeMCPServer(c.Request.Context(), url)
			resource.ProbeResult = &result
		}
	}
	published, err := h.store.PublishResource(resource, who.LoginName)
	if err != nil {
		fail(c, apperr.New(apperr.Invalid, err.Error()))
		return
	}
	c.JSON(http.StatusCreated, gin.H{"resource": published})
}

// mcpServerURL reads the url of an MCP server definition, when it has one.
func mcpServerURL(content any) string {
	fields, ok := content.(map[string]any)
	if !ok {
		return ""
	}
	url, _ := fields["url"].(string)
	return strings.TrimSpace(url)
}
