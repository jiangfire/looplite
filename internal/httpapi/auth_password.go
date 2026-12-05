package httpapi

// The login route: POST /api/auth/password. The body is JSON
// {login, password}; a success answers 200 and sets the session cookie, and a
// failure answers 4xx with a JSON {error, code?} body. The route also limits
// how often one client may try, so that case is reported as a limit and not
// as a wrong password.
//
// The page text is Chinese, the server keeps its own messages in English: the
// status decides what the reader sees.

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"looplite/internal/apperr"

	"github.com/gin-gonic/gin"
)

const (
	// maxLoginBody caps the body of a login request.
	maxLoginBody = 4096
	// maxLoginName caps the login name.
	maxLoginName = 64
	// maxLoginSecret caps the credential that is presented.
	maxLoginSecret = 256
)

// The login budget of one API server: how often one client may try, how long
// the budget lasts, and how many clients are counted at once.
const (
	passwordAttemptLimit   = 10
	passwordAttemptWindow  = time.Minute
	passwordAttemptSources = 4096
)

// passwordAttempts counts the login attempts of one client.
type passwordAttempts struct {
	count int
	until time.Time
}

// passwordLimiter is the brute-force budget of one API server. Every login
// request spends one attempt, so that the answer does not tell a caller
// whether an account exists.
type passwordLimiter struct {
	mu      sync.Mutex
	entries map[string]passwordAttempts
	now     func() time.Time
}

func newPasswordLimiter() *passwordLimiter {
	return &passwordLimiter{entries: map[string]passwordAttempts{}, now: time.Now}
}

// allow spends one attempt of the budget of one client.
func (l *passwordLimiter) allow(client string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for key, entry := range l.entries {
		if now.After(entry.until) {
			delete(l.entries, key)
		}
	}
	entry := l.entries[client]
	if entry.count >= passwordAttemptLimit || (entry.count == 0 && len(l.entries) >= passwordAttemptSources) {
		return false
	}
	if entry.count == 0 {
		entry.until = now.Add(passwordAttemptWindow)
	}
	entry.count++
	l.entries[client] = entry
	return true
}

// loginPassword is the body of the login route.
type loginPassword struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

// password serves POST /api/auth/password.
func (h *authHandlers) password(c *gin.Context) {
	// The shell is the only caller of this route, and it sends the origin of
	// the page with every request. A request without a matching origin did
	// not come from the shell.
	if !sameOrigin(c) {
		fail(c, apperr.New(apperr.Forbidden, "invalid request origin"))
		return
	}
	if !h.limiter.allow(clientKey(c)) {
		fail(c, apperr.New(apperr.TooManyRequests, "Too many attempts. Try again in a minute."))
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxLoginBody))
	if err != nil {
		fail(c, apperr.New(apperr.Invalid, "invalid login request"))
		return
	}
	var input loginPassword
	if err := json.Unmarshal(body, &input); err != nil {
		fail(c, apperr.New(apperr.Invalid, "invalid login request"))
		return
	}
	login := strings.TrimSpace(input.Login)
	if login == "" || len(login) > maxLoginName || input.Password == "" || len(input.Password) > maxLoginSecret {
		fail(c, apperr.New(apperr.Invalid, "invalid login request"))
		return
	}
	user, found := h.users.UserByLoginName(login)
	if !found || !h.users.CheckUserCredential(user.ID, input.Password) {
		fail(c, apperr.New(apperr.Unauthorized, "Invalid username or password"))
		return
	}
	// Only the right credential learns that the account is stopped.
	if user.Disabled() {
		fail(c, apperr.New(apperr.Forbidden, "This account is disabled.").With("code", "account_disabled"))
		return
	}
	token, err := h.sessions.SignUser(sessionIdentity(user))
	if err != nil {
		fail(c, apperr.New(apperr.Unavailable, "cannot start a session"))
		return
	}
	h.setSessionCookie(c, token)
	identity := sessionIdentity(user)
	c.JSON(http.StatusOK, gin.H{"user": sessionUser(identity)})
}

// sameOrigin reports whether the request comes from the host that serves the
// page.
func sameOrigin(c *gin.Context) bool {
	origin, err := url.Parse(c.GetHeader("Origin"))
	if err != nil || origin.Host == "" || origin.Host != c.Request.Host {
		return false
	}
	return origin.Scheme == "http" || origin.Scheme == "https"
}

// clientKey names the client of a request. The address of the connection is
// used, not a header: a header is written by the caller and would let it
// walk around its own budget.
func clientKey(c *gin.Context) string {
	host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		return c.Request.RemoteAddr
	}
	return host
}
