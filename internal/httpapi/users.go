package httpapi

// The account management routes. Opening an account, resetting its
// credential and disabling it are operations-desk actions: the platform has
// no self-service signup, so an account exists because a platform admin
// opened it. Every route here answers to a browser session of a platform
// admin — never to an API token, and never to the MCP exit.

import (
	"net/http"
	"strconv"
	"strings"

	"looplite/internal/apperr"
	"looplite/internal/domain"
	"looplite/internal/repo"

	"github.com/gin-gonic/gin"
)

// usersHandlers serves the account management routes.
type usersHandlers struct {
	store *repo.Store
}

// newUsersHandlers builds the handlers of the account routes.
func newUsersHandlers(store *repo.Store) *usersHandlers {
	return &usersHandlers{store: store}
}

// userJSON is an account as the management page sees it. It carries no
// secret: the credential lives sealed in its own table.
func userJSON(u domain.User) gin.H {
	return gin.H{
		"id":              u.ID,
		"staffId":         u.StaffID,
		"loginName":       u.LoginName,
		"chineseName":     u.ChineseName,
		"deptId":          u.DeptID,
		"deptName":        u.DeptName,
		"platformRole":    u.PlatformRole,
		"isPlatformAdmin": domain.IsPlatformAdmin(u),
		"disabledAt":      u.DisabledAt,
		"disabledBy":      u.DisabledBy,
		"createdAt":       u.CreatedAt,
		"updatedAt":       u.UpdatedAt,
	}
}

func (h *usersHandlers) list(c *gin.Context) {
	users := h.store.Users()
	out := make([]gin.H, 0, len(users))
	for _, u := range users {
		out = append(out, userJSON(u))
	}
	c.JSON(http.StatusOK, gin.H{"users": out, "total": len(out)})
}

type userCreateBody struct {
	LoginName     string `json:"loginName"`
	StaffID       int    `json:"staffId"`
	ChineseName   string `json:"chineseName"`
	DeptID        int    `json:"deptId"`
	DeptName      string `json:"deptName"`
	Password      string `json:"password"`
	PlatformAdmin bool   `json:"platformAdmin"`
}

func (h *usersHandlers) create(c *gin.Context) {
	var body userCreateBody
	if !decodeJSON(c, &body) {
		return
	}
	loginName := strings.TrimSpace(body.LoginName)
	chineseName := strings.TrimSpace(body.ChineseName)
	deptName := strings.TrimSpace(body.DeptName)
	if refuseTooLongID(c, "loginName", loginName, domain.LoginNameWidth) ||
		refuseTooLongID(c, "chineseName", chineseName, domain.LoginNameWidth) ||
		refuseTooLongID(c, "deptName", deptName, domain.LoginNameWidth) {
		return
	}
	if loginName == "" || chineseName == "" {
		fail(c, apperr.New(apperr.Invalid, "loginName and chineseName are required"))
		return
	}
	if body.Password == "" {
		fail(c, apperr.New(apperr.Invalid, "password is required"))
		return
	}
	if len(body.Password) > maxLoginSecret {
		fail(c, apperr.Newf(apperr.Invalid, "password must be at most %d bytes", maxLoginSecret))
		return
	}
	if _, taken := h.store.UserByLoginName(loginName); taken {
		fail(c, apperr.Newf(apperr.Conflict, "login name %q is already taken", loginName))
		return
	}
	user := domain.User{
		StaffID:     body.StaffID,
		LoginName:   loginName,
		ChineseName: chineseName,
		DeptID:      body.DeptID,
		DeptName:    deptName,
	}
	if body.PlatformAdmin {
		user.PlatformRole = domain.PlatformRoleAdmin
	}
	if err := h.store.PutUser(user); err != nil {
		failErr(c, err)
		return
	}
	saved, _ := h.store.UserByLoginName(loginName)
	if err := h.store.SetUserCredential(saved.ID, body.Password); err != nil {
		// The account row exists now but cannot sign in until its credential
		// lands. The admin resets the password once the keyring is back.
		failErr(c, err)
		return
	}
	saved, _ = h.store.User(saved.ID)
	c.JSON(http.StatusCreated, gin.H{"user": userJSON(saved)})
}

type userPatchBody struct {
	Disabled *bool `json:"disabled"`
}

func (h *usersHandlers) patch(c *gin.Context) {
	id, ok := userIDParam(c)
	if !ok {
		return
	}
	var body userPatchBody
	if !decodeJSON(c, &body) {
		return
	}
	if body.Disabled == nil {
		fail(c, apperr.New(apperr.Invalid, "disabled must be true or false"))
		return
	}
	target, found := h.store.User(id)
	if !found {
		fail(c, apperr.Newf(apperr.NotFound, "account %d does not exist", id))
		return
	}
	who := mustCaller(c)
	if *body.Disabled && target.ID == who.UserID {
		fail(c, apperr.New(apperr.Invalid, "you cannot disable your own account"))
		return
	}
	if err := h.store.SetUserDisabled(id, *body.Disabled, who.LoginName); err != nil {
		failErr(c, err)
		return
	}
	saved, _ := h.store.User(id)
	c.JSON(http.StatusOK, gin.H{"user": userJSON(saved)})
}

type userPasswordBody struct {
	Password string `json:"password"`
}

func (h *usersHandlers) resetPassword(c *gin.Context) {
	id, ok := userIDParam(c)
	if !ok {
		return
	}
	var body userPasswordBody
	if !decodeJSON(c, &body) {
		return
	}
	if body.Password == "" {
		fail(c, apperr.New(apperr.Invalid, "password is required"))
		return
	}
	if len(body.Password) > maxLoginSecret {
		fail(c, apperr.Newf(apperr.Invalid, "password must be at most %d bytes", maxLoginSecret))
		return
	}
	if _, found := h.store.User(id); !found {
		fail(c, apperr.Newf(apperr.NotFound, "account %d does not exist", id))
		return
	}
	if err := h.store.SetUserCredential(id, body.Password); err != nil {
		failErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// userIDParam reads the :id path parameter as an account id.
func userIDParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		fail(c, apperr.New(apperr.Invalid, "bad account id"))
		return 0, false
	}
	return id, true
}
