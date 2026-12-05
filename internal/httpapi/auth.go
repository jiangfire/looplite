package httpapi

// The login route and the session it hands out. A browser signs in with a
// login name and a credential; the platform answers with a signed session
// cookie and reads that cookie back on every later request.

import (
	"net/http"
	"time"

	"looplite/internal/apperr"
	"looplite/internal/authsession"
	"looplite/internal/domain"
	"looplite/internal/repo"

	"github.com/gin-gonic/gin"
)

// sessionCookieName is the name of the cookie that carries the signed
// session.
const sessionCookieName = "looplite_session"

// authHandlers serves the login route and reads the session back.
type authHandlers struct {
	users    *repo.UsersRepo
	sessions *authsession.Client
	limiter  *passwordLimiter
}

// newAuthHandlers builds the handlers of the login route.
func newAuthHandlers(store *repo.Store, sessions *authsession.Client) *authHandlers {
	return &authHandlers{
		users:    store.UsersRepo,
		sessions: sessions,
		limiter:  newPasswordLimiter(),
	}
}

// currentUser answers with the identity of the signed-in browser.
func (h *authHandlers) currentUser(c *gin.Context) {
	user, ok := h.session(c)
	if !ok {
		fail(c, apperr.New(apperr.Unauthorized, "not signed in"))
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": sessionUser(user)})
}

// session returns the identity of the signed-in browser, or false when the
// request carries no usable session.
func (h *authHandlers) session(c *gin.Context) (*authsession.User, bool) {
	token, err := c.Cookie(sessionCookieName)
	if err != nil || token == "" {
		return nil, false
	}
	user, err := h.sessions.ParseSignedUser(token)
	if err != nil || user == nil {
		return nil, false
	}
	return user, true
}

// setSessionCookie hands the signed session to the browser.
func (h *authHandlers) setSessionCookie(c *gin.Context, token string) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   c.Request.TLS != nil,
	})
}

// sessionIdentity turns an account into the identity the session carries.
func sessionIdentity(user domain.User) *authsession.User {
	return &authsession.User{
		ID: user.ID, StaffID: user.StaffID, LoginName: user.LoginName,
		ChineseName: user.ChineseName, DeptID: user.DeptID, DeptName: user.DeptName,
		IsPlatformAdmin: domain.IsPlatformAdmin(user), AuthTime: time.Now().UTC(),
	}
}

// sessionUser is the identity as the browser sees it.
func sessionUser(user *authsession.User) gin.H {
	return gin.H{
		"id":              user.ID,
		"loginName":       user.LoginName,
		"chineseName":     user.ChineseName,
		"isGuest":         user.IsGuest,
		"isPlatformAdmin": user.IsPlatformAdmin,
	}
}
