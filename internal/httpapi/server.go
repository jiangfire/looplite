// Package httpapi serves the platform's HTTP surface: the service-level
// endpoints, the API contract, the domain routes and the embedded web shell.
//
// Every domain has its own handler struct that is injected into Server; the
// Server itself only owns the service-level endpoints and the assembly.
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
	"looplite/internal/llm"
	"looplite/internal/preview"
	"looplite/internal/repo"
	webassets "looplite/web"

	"github.com/gin-gonic/gin"
)

// Server holds the dependencies the routes share and owns the service-level
// endpoints. Domain handlers are injected here as pointers when they exist.
type Server struct {
	repo       *repo.Store
	preview    *preview.Service
	auth       *authHandlers
	workOrders *workOrdersHandlers
	resources  *resourcesHandlers
	tokens     *tokenHandlers
	flow       *flowHandlers
	projects   *projectsHandlers
	users      *usersHandlers
	schedule   *scheduleHandlers
	issues     *issuesHandlers
	notifs     *notificationsHandlers
	started    time.Time
}

// New builds the router for a store, the preview service and the LLM client
// of the self-optimization loop (nil or unconfigured turns proposals off).
func New(store *repo.Store, previews *preview.Service, client *llm.Client) *gin.Engine {
	s := &Server{repo: store, preview: previews, started: time.Now().UTC()}
	s.auth = newAuthHandlers(store, authsession.NewClientFromEnv())
	s.workOrders = newWorkOrdersHandlers(store)
	s.resources = newResourcesHandlers(store)
	s.tokens = newTokenHandlers(store)
	s.flow = newFlowHandlers(store, client)
	s.projects = newProjectsHandlers(store)
	s.users = newUsersHandlers(store)
	s.schedule = newScheduleHandlers(store)
	s.issues = newIssuesHandlers(store)
	s.notifs = newNotificationsHandlers(store)
	return s.router()
}

// router wires the service-level endpoints, the domain routes and the static
// shell.
func (s *Server) router() *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery())

	api := router.Group("/api")
	api.GET("/health", s.health)
	api.GET("/openapi.yaml", s.openAPI)
	api.POST("/auth/password", s.auth.password)
	api.GET("/auth/session", s.auth.currentUser)

	// The domain routes ask for an identity: a browser session is a human, a
	// bearer token is the agent side. The manual gate and the requirement
	// edits answer to humans only (D22).
	orders := api.Group("/work-orders", s.requireCaller)
	orders.GET("", s.workOrders.list)

	// The project routes (A5): the registry the work orders reference.
	// Reading it is for every caller; opening and renaming a project is an
	// operations-desk action — a platform admin on a browser session, never
	// the token side.
	// 定时规则：读注册表对任何 caller 开（与项目注册表同形），动规则
	// 只归平台管理员的浏览器会话。MCP 出口不见这些路由。
	rules := api.Group("/schedule-rules", s.requireCaller)
	rules.GET("", s.schedule.list)
	rules.POST("", s.requireHuman, s.requirePlatformAdmin, s.schedule.create)
	rules.PATCH("/:id", s.requireHuman, s.requirePlatformAdmin, s.schedule.patch)
	rules.DELETE("/:id", s.requireHuman, s.requirePlatformAdmin, s.schedule.delete)

	projects := api.Group("/projects", s.requireCaller)
	projects.GET("", s.projects.list)
	projects.POST("", s.requireHuman, s.requirePlatformAdmin, s.projects.create)
	projects.PATCH("/:id", s.requireHuman, s.requirePlatformAdmin, s.projects.patch)

	// The account routes (A5): opening an account, resetting its credential
	// and disabling it are operations-desk actions — a platform admin on a
	// browser session, never a token, never the MCP exit. The roster answers
	// to the same key: it is who the platform employs.
	users := api.Group("/users", s.requireHuman, s.requirePlatformAdmin)
	users.GET("", s.users.list)
	users.POST("", s.users.create)
	users.PATCH("/:id", s.users.patch)
	users.POST("/:id/password", s.users.resetPassword)

	// The requirement routes (A5, plan D20): the pool the work orders come
	// from. Reading it is for every caller — an agent looks up the issue its
	// work order carries out. Filing, moving and commenting are everyday
	// human work: they need a browser session, but no platform admin.
	issues := api.Group("/issues", s.requireCaller)
	issues.GET("", s.issues.list)
	issues.GET("/:id", s.issues.show)
	issues.POST("", s.requireHuman, s.issues.create)
	issues.PATCH("/:id", s.requireHuman, s.issues.patch)
	issues.POST("/:id/comments", s.requireHuman, s.issues.comment)

	// The mention inbox (A-MENTIONS): every caller reads their own inbox,
	// and marking read is an explicit action on it. The list never mutates
	// anything, and the MCP exit never sees these routes — notifications
	// are a person's business.
	notifs := api.Group("/notifications", s.requireCaller)
	notifs.GET("", s.notifs.list)
	notifs.POST("/:id/read", s.notifs.markRead)

	orders.POST("", s.workOrders.create)
	orders.GET("/:id", s.workOrders.get)
	orders.PATCH("/:id", s.workOrders.patch)
	orders.POST("/:id/claim", s.workOrders.claim)
	orders.POST("/:id/comments", s.workOrders.comments)
	orders.POST("/:id/outputs", s.workOrders.outputs)
	orders.POST("/:id/submit", s.workOrders.submit)
	orders.POST("/:id/watchers", s.workOrders.watchers)
	api.POST("/work-orders/:id/review", s.requireHuman, s.workOrders.review)

	resources := api.Group("/resources", s.requireCaller)
	resources.GET("", s.resources.list)
	resources.GET("/:type/:id", s.resources.get)
	api.POST("/resources", s.requireHuman, s.resources.publish)

	tokens := api.Group("/auth/tokens", s.requireHuman)
	tokens.POST("", s.tokens.mint)
	tokens.GET("", s.tokens.list)
	tokens.DELETE("/:id", s.tokens.revoke)

	// The template catalog is read-only; versioned writes go through the
	// proposal review of A3. The proposal routes are the web side of the
	// self-optimization loop: humans propose, decide and roll back.
	api.GET("/flow-templates", s.requireCaller, s.flow.list)
	proposals := api.Group("/workflow-template-proposals", s.requireHuman)
	proposals.POST("", s.flow.createProposal)
	proposals.GET("", s.flow.listProposals)
	proposals.GET("/:id", s.flow.getProposal)
	proposals.PUT("/:id", s.flow.decideProposal)
	proposals.POST("/:id/rollback", s.flow.rollbackProposal)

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
