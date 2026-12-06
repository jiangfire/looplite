package httpapi

// The identity of an API caller. A browser session is a human; a personal
// access token is the agent side. The manual gate and the human edits answer
// to humans only, so an agent cannot approve its own work (D22).

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"looplite/internal/apperr"

	"github.com/gin-gonic/gin"
)

// caller is the resolved identity of one API request.
type caller struct {
	UserID    int64
	LoginName string
	// Human reports whether the request came in on a browser session. A
	// request on a personal access token is the agent side.
	Human bool
}

// callerContextKey is the gin context key the resolved caller travels under.
const callerContextKey = "looplite.caller"

// requireCaller resolves the identity of the request and refuses it when it
// carries neither a session nor a token.
func (s *Server) requireCaller(c *gin.Context) {
	if who, ok := s.resolveCaller(c); ok {
		c.Set(callerContextKey, who)
		c.Next()
		return
	}
	fail(c, apperr.New(apperr.Unauthorized, "authentication required"))
	c.Abort()
}

// requireHuman is requireCaller for the routes only a human may use: the
// manual gate, human edits and publishing resources.
func (s *Server) requireHuman(c *gin.Context) {
	who, ok := s.resolveCaller(c)
	if !ok {
		fail(c, apperr.New(apperr.Unauthorized, "authentication required"))
		c.Abort()
		return
	}
	if !who.Human {
		fail(c, apperr.New(apperr.Forbidden, "this route answers to a browser session, not a token"))
		c.Abort()
		return
	}
	c.Set(callerContextKey, who)
	c.Next()
}

// requirePlatformAdmin is requireHuman for the operations plane (A5):
// opening projects, managing accounts, the schedule rules. The token side
// never passes, and neither does a human without the platform admin role —
// a browser session alone is not the operations desk.
func (s *Server) requirePlatformAdmin(c *gin.Context) {
	who, ok := s.resolveCaller(c)
	if !ok {
		fail(c, apperr.New(apperr.Unauthorized, "authentication required"))
		c.Abort()
		return
	}
	if !who.Human {
		fail(c, apperr.New(apperr.Forbidden, "this route answers to a browser session, not a token"))
		c.Abort()
		return
	}
	// IsPlatformAdmin honors the environment allowlist first, so an
	// operator named there keeps the keys even when the row lost its role.
	if !s.repo.IsPlatformAdmin(who.LoginName) {
		fail(c, apperr.New(apperr.Forbidden, "this route answers to a platform admin"))
		c.Abort()
		return
	}
	c.Set(callerContextKey, who)
	c.Next()
}

// resolveCaller reads the bearer token or the session cookie of the request.
func (s *Server) resolveCaller(c *gin.Context) (caller, bool) {
	if header := strings.TrimSpace(c.GetHeader("Authorization")); header != "" {
		token, found := strings.CutPrefix(header, "Bearer ")
		if !found {
			return caller{}, false
		}
		sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
		apiToken, ok := s.repo.ActiveAPITokenByHash(hex.EncodeToString(sum[:]), time.Now().UTC())
		if !ok {
			return caller{}, false
		}
		user, found := s.repo.User(apiToken.UserID)
		if !found || user.Disabled() {
			return caller{}, false
		}
		return caller{UserID: user.ID, LoginName: user.LoginName}, true
	}
	if user, ok := s.auth.session(c); ok {
		if user.IsGuest {
			return caller{}, false
		}
		// The session cookie is a signed name, not a live grant: re-read
		// the row so a disabled account's existing browser session dies
		// with the account (the token branch checks the same way).
		row, found := s.repo.User(user.ID)
		if !found || row.Disabled() {
			return caller{}, false
		}
		return caller{UserID: row.ID, LoginName: row.LoginName, Human: true}, true
	}
	return caller{}, false
}

// mustCaller returns the caller requireCaller resolved. Handlers behind the
// middleware never see a request without one.
func mustCaller(c *gin.Context) caller {
	value, _ := c.Get(callerContextKey)
	who, _ := value.(caller)
	return who
}

// decodeJSON reads a JSON body with a size limit.
func decodeJSON(c *gin.Context, v any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if err := c.ShouldBindJSON(v); err != nil {
		fail(c, apperr.Newf(apperr.Invalid, "invalid request body: %v", err))
		return false
	}
	return true
}
