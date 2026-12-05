// Package httpapi serves the platform's HTTP surface: the service-level
// endpoints, the API contract and the embedded web shell.
//
// The domain routes are not here yet. They arrive with the workflow,
// work-order and resource-hub rebuild, and every new domain gets its own
// handler struct that is injected into Server.
package httpapi

import (
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	apidocs "looplite/docs/api"
	"looplite/internal/apperr"
	"looplite/internal/authsession"
	"looplite/internal/preview"
	"looplite/internal/repo"
	webassets "looplite/web"

	"github.com/gin-gonic/gin"
)

// Server holds the dependencies the routes share and owns the service-level
// endpoints. Domain handlers are injected here as pointers when they exist.
type Server struct {
	repo    *repo.Store
	preview *preview.Service
	auth    *authHandlers
	started time.Time
}

// New builds the router for a store and the preview service.
func New(store *repo.Store, previews *preview.Service) *gin.Engine {
	s := &Server{repo: store, preview: previews, started: time.Now().UTC()}
	s.auth = newAuthHandlers(store, authsession.NewClientFromEnv())
	return s.router()
}

// router wires the service-level endpoints and the static shell.
func (s *Server) router() *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery())

	api := router.Group("/api")
	api.GET("/health", s.health)
	api.GET("/openapi.yaml", s.openAPI)
	api.POST("/auth/password", s.auth.password)
	api.GET("/auth/session", s.auth.currentUser)

	// The shell is a single-page app: an unknown path falls back to its
	// index. The API answers with JSON instead of the shell.
	router.NoRoute(s.shell)
	return router
}

// health reports that the process is up and which optional services it runs.
func (s *Server) health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":        "ok",
		"service":       "looplite",
		"uptimeSeconds": int64(time.Since(s.started).Seconds()),
		"preview":       s.preview != nil && s.preview.Enabled(),
	})
}

// openAPI serves the API contract the MCP exit builds its tool schemas from.
func (s *Server) openAPI(c *gin.Context) {
	c.Data(http.StatusOK, apidocs.ContentType, apidocs.OpenAPI)
}

// shell serves the embedded web shell from the embedded filesystem.
func (s *Server) shell(c *gin.Context) {
	requested := strings.TrimPrefix(path.Clean("/"+c.Request.URL.Path), "/")
	if requested == "" || requested == "." {
		requested = "index.html"
	}
	if strings.HasPrefix(requested, "api/") {
		fail(c, apperr.New(apperr.NotFound, "接口不存在"))
		return
	}
	body, err := webassets.Files.ReadFile(requested)
	if err != nil {
		body, err = webassets.Files.ReadFile("index.html")
		if err != nil {
			fail(c, apperr.New(apperr.Unavailable, "网页壳没有随二进制内嵌"))
			return
		}
		requested = "index.html"
	}
	contentType := mime.TypeByExtension(path.Ext(requested))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Data(http.StatusOK, contentType, body)
}
