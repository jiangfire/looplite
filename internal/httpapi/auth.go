package httpapi

import (
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	auth "looplite/internal/authsession"

	"github.com/gin-gonic/gin"
)

const authCookieName = "agentflow_user"

// authSessionTTL 是浏览器会话的最长有效期。Cookie 的 MaxAge 与 requestUser 对
// AuthTime 的校验必须共用同一个时长：一旦两者脱节，就会出现 Cookie 一直被续期、
// 而 AuthTime 早已过期的"半失效"状态——/api/auth/current 报告已登录，受保护接口
// 却一律 401，用户既进不去也无法自动重新登录。
const authSessionTTL = 7 * 24 * time.Hour

// authSessionExpired 判断已签名的浏览器会话是否超过 authSessionTTL。
// AuthTime 为零值（历史 Cookie）时视为未过期，避免误伤。
func authSessionExpired(user *auth.User) bool {
	return user != nil && !user.AuthTime.IsZero() && time.Since(user.AuthTime) > authSessionTTL
}

type authHandlers struct {
	*deps
}

func secureRequest(r *http.Request) bool {
	if r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		return true
	}
	enabled, err := strconv.ParseBool(strings.TrimSpace(os.Getenv("LOOPLITE_SECURE_COOKIES")))
	return err == nil && enabled
}

// Local acceptance login is opt-in and restricted to direct loopback requests.
func (h *authHandlers) authLocal(c *gin.Context) {
	login := strings.TrimSpace(os.Getenv("LOOPLITE_LOCAL_LOGIN_USER"))
	enabled := login != "" && isLoopbackAddr(c.Request.RemoteAddr) && c.GetHeader("X-Forwarded-For") == "" && c.GetHeader("Forwarded") == ""
	if c.Request.Method == http.MethodGet {
		c.JSON(http.StatusOK, map[string]bool{"enabled": enabled})
		return
	}
	origin, err := url.Parse(c.GetHeader("Origin"))
	if !enabled || err != nil || origin.Host != c.Request.Host || (origin.Scheme != "http" && origin.Scheme != "https") {
		c.JSON(http.StatusForbidden, map[string]string{"error": "本地验收登录未启用或请求来源不允许"})
		return
	}
	u, ok := h.repo.UserByLoginName(login)
	if !ok {
		c.JSON(http.StatusNotFound, map[string]string{"error": "本地验收用户不存在"})
		return
	}
	if u.Disabled() {
		c.JSON(http.StatusForbidden, map[string]string{"error": accountDisabledMessage, "code": "account_disabled"})
		return
	}
	user := &auth.User{ID: u.ID, StaffID: u.StaffID, LoginName: u.LoginName, ChineseName: u.ChineseName, DeptID: u.DeptID, DeptName: u.DeptName, AuthTime: time.Now().UTC(), AvatarURL: auth.AvatarURL(u.LoginName, 100)}
	token, err := h.getAuthClient().SignUser(user)
	if err != nil {
		respond(c, err)
		return
	}
	h.setAuthCookie(c.Writer, c.Request, token)
	c.JSON(http.StatusOK, map[string]any{"user": h.annotateUser(user)})
}

func getHeaderCaseInsensitive(r *http.Request, key string) string {
	if v := r.Header.Get(key); v != "" {
		return v
	}
	keyLower := strings.ToLower(key)
	for k, vals := range r.Header {
		if strings.ToLower(k) == keyLower && len(vals) > 0 {
			return vals[0]
		}
	}
	return ""
}

// syncAuthUserRecord reconciles an authenticated user with the users table:
// an existing row supplies ID and non-empty profile fields (StaffID only when
// the caller has none); a missing row is persisted and its ID read back.
// source ("local" / "cookie") only labels the persist-failure log line.
func (h *authHandlers) syncAuthUserRecord(user *auth.User, source string) {
	if h.repo == nil {
		return
	}
	if existing, ok := h.repo.UserByLoginName(user.LoginName); ok {
		user.ID = existing.ID
		if existing.ChineseName != "" {
			user.ChineseName = existing.ChineseName
		}
		if existing.DeptName != "" {
			user.DeptName = existing.DeptName
		}
		if existing.DeptID > 0 {
			user.DeptID = existing.DeptID
		}
		if existing.StaffID > 0 && user.StaffID == 0 {
			user.StaffID = existing.StaffID
		}
		return
	}
	// 数据库未查到该用户，但请求已经合法登录，执行写表补齐
	if putErr := h.repo.PutUser(user.ToDomain()); putErr != nil {
		log.Printf("[auth] persist %s user %s failed: %v", source, user.LoginName, putErr)
	} else if saved, ok := h.repo.UserByLoginName(user.LoginName); ok {
		user.ID = saved.ID
	}
}

func (h *authHandlers) authCurrent(c *gin.Context) {
	r := c.Request

	// 1. 检查业务 Cookie (agentflow_user)
	cookie, err := r.Cookie(authCookieName)
	if err == nil && cookie != nil && cookie.Value != "" {
		user, parseErr := h.getAuthClient().ParseSignedUser(cookie.Value)
		if parseErr == nil && user != nil && !user.IsGuest {
			// 会话超过 authSessionTTL：清掉过期 Cookie 并落到下面的访客分支。
			// 否则这里会用原始 AuthTime 重新签发一个"看起来仍然登录"的 Cookie，
			// 而受保护接口按同一时长判定 401，用户将永久卡在启动失败页面上。
			if authSessionExpired(user) {
				h.clearAuthCookie(c.Writer, r)
			} else if h.loginDisabled(user.LoginName) {
				// 停用 ends the session at once: drop the cookie and say why.
				h.clearAuthCookie(c.Writer, r)
				h.disabledGuest(c)
				return
			} else {
				if user.LoginName != "" {
					h.syncAuthUserRecord(user, "cookie")
					user.AvatarURL = auth.AvatarURL(user.LoginName, 100)
				}
				if token, signErr := h.getAuthClient().SignUser(user); signErr == nil && token != "" {
					h.setAuthCookie(c.Writer, c.Request, token)
				}
				c.JSON(http.StatusOK, map[string]any{"user": h.annotateUser(user), "authRequired": authRequired()})
				return
			}
		}
	}

	// Preview-only: this process is explicitly opted in, auth is off, and a
	// local acceptance user is configured. Sign that user in so the IP preview
	// does not sit on the guest session and nag the assistant.
	if user, ok := h.previewLocalAuthUser(); ok {
		if token, signErr := h.getAuthClient().SignUser(user); signErr == nil && token != "" {
			h.setAuthCookie(c.Writer, c.Request, token)
		}
		c.JSON(http.StatusOK, map[string]any{"user": h.annotateUser(user), "authRequired": false})
		return
	}

	// 2. 兜底为访客身份，附带本地登录页地址 loginUrl
	c.JSON(http.StatusOK, map[string]any{
		"user":         auth.FallbackGuestUser(),
		"loginUrl":     "/login.html",
		"authRequired": authRequired(),
	})
}

// disabledGuest answers a sign-in of a 停用 account: the guest identity plus
// the reason, so the login page can say the account is disabled.
func (h *authHandlers) disabledGuest(c *gin.Context) {
	c.JSON(http.StatusOK, map[string]any{
		"user":            auth.FallbackGuestUser(),
		"loginUrl":        "/login.html",
		"authRequired":    authRequired(),
		"accountDisabled": true,
		"error":           accountDisabledMessage,
	})
}

func (h *authHandlers) authLogout(c *gin.Context) {
	h.clearAuthCookie(c.Writer, c.Request)
	c.JSON(http.StatusOK, map[string]any{"user": auth.FallbackGuestUser()})
}

func (h *authHandlers) setAuthCookie(w http.ResponseWriter, r *http.Request, signedToken string) {
	cookie := &http.Cookie{
		Name:     authCookieName,
		Value:    signedToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secureRequest(r),
		MaxAge:   int(authSessionTTL.Seconds()),
	}
	http.SetCookie(w, cookie)
}

func (h *authHandlers) clearAuthCookie(w http.ResponseWriter, r *http.Request) {
	cookie := &http.Cookie{
		Name:     authCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secureRequest(r),
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	}
	http.SetCookie(w, cookie)
}

func (h *authHandlers) authPhoto(c *gin.Context) {
	username := strings.TrimSpace(c.Param("username"))
	specStr := strings.TrimSpace(c.Param("spec"))

	if username == "" {
		username = strings.TrimSpace(c.Query("username"))
	}
	if specStr == "" {
		specStr = strings.TrimSpace(c.Query("spec"))
	}

	if username == "" {
		// 未显式指定用户名时，尝试拉取当前登录用户的头像
		if curUser, ok := h.requestUser(c.Request, false); ok && curUser != nil && !curUser.IsGuest && curUser.LoginName != "" {
			username = curUser.LoginName
		}
	}
	if username == "" {
		c.JSON(http.StatusBadRequest, map[string]string{"error": "username is required"})
		return
	}

	name, err := auth.SanitizeUsername(username)
	if err != nil {
		c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid username"})
		return
	}
	c.Header("Cache-Control", "public, max-age=86400")
	c.Data(http.StatusOK, "image/svg+xml", initialsAvatar(name))
}
