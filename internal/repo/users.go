package repo

import (
	"errors"
	"os"
	"sort"
	"strings"
	"time"

	"looplite/internal/domain"
)

// platformAdminsEnv holds extra logins that always hold the platform-admin
// role, so an operator can grant the role without a code change.
const platformAdminsEnv = "LOOPLITE_PLATFORM_ADMINS"

// EnvPlatformAdmins returns the allowlisted logins from the environment.
func EnvPlatformAdmins() []string {
	raw := strings.TrimSpace(os.Getenv(platformAdminsEnv))
	if raw == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\t'
	})
	out := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, part := range parts {
		login := strings.ToLower(strings.TrimSpace(part))
		if login == "" || seen[login] {
			continue
		}
		seen[login] = true
		out = append(out, login)
	}
	return out
}

// IsAllowlistedPlatformAdmin reports whether the login is pinned by the
// environment.
func IsAllowlistedPlatformAdmin(loginName string) bool {
	return loginInFold(loginName, EnvPlatformAdmins())
}

func loginInFold(loginName string, names []string) bool {
	login := strings.ToLower(strings.TrimSpace(loginName))
	if login == "" {
		return false
	}
	for _, name := range names {
		if login == strings.ToLower(strings.TrimSpace(name)) {
			return true
		}
	}
	return false
}

// userFromRow maps a users row onto the domain entity.
func userFromRow(row userRow) domain.User {
	u := domain.User{
		ID:           row.ID,
		StaffID:      row.StaffID,
		LoginName:    row.LoginName,
		ChineseName:  row.ChineseName,
		DeptID:       row.DeptID,
		DeptName:     row.DeptName,
		PlatformRole: row.PlatformRole,
		DisabledAt:   row.DisabledAt,
		DisabledBy:   row.DisabledBy,
	}
	if row.Created != nil {
		u.CreatedAt = *row.Created
	}
	if row.Updated != nil {
		u.UpdatedAt = *row.Updated
	}
	return u
}

// Users returns every account, ordered by login name.
func (r *UsersRepo) Users() []domain.User {
	var rows []userRow
	if err := r.DB.Order("login_name ASC").Find(&rows).Error; err != nil {
		return []domain.User{}
	}
	out := make([]domain.User, 0, len(rows))
	for _, row := range rows {
		out = append(out, userFromRow(row))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LoginName < out[j].LoginName })
	return out
}

// User returns the account with the given id.
func (r *UsersRepo) User(id int64) (domain.User, bool) {
	if id <= 0 {
		return domain.User{}, false
	}
	var row userRow
	if err := r.DB.Where("id = ?", id).Take(&row).Error; err != nil {
		return domain.User{}, false
	}
	return userFromRow(row), true
}

// UserByLoginName returns the account with the given login name.
func (r *UsersRepo) UserByLoginName(loginName string) (domain.User, bool) {
	loginName = strings.TrimSpace(loginName)
	if loginName == "" {
		return domain.User{}, false
	}
	var row userRow
	if r.isMySQL() {
		// The MySQL collation is already case-insensitive and keeps the index
		// usable.
		if err := r.DB.Where("login_name = ?", loginName).Take(&row).Error; err != nil {
			return domain.User{}, false
		}
		return userFromRow(row), true
	}
	if err := r.DB.Where("LOWER(login_name) = LOWER(?)", loginName).Take(&row).Error; err != nil {
		return domain.User{}, false
	}
	return userFromRow(row), true
}

// UserByStaffID returns the account with the given staff id.
func (r *UsersRepo) UserByStaffID(staffID int) (domain.User, bool) {
	var row userRow
	if err := r.DB.Where("staff_id = ?", staffID).Take(&row).Error; err != nil {
		return domain.User{}, false
	}
	return userFromRow(row), true
}

// PutUser writes the identity of an account. The platform stores no vendor
// credential on the user, so this writes the identity columns only.
func (r *UsersRepo) PutUser(v domain.User) error {
	if v.LoginName == "" && v.StaffID == 0 && v.ID == 0 {
		return errors.New("user loginName, staffId, or ID is required")
	}
	now := time.Now().UTC()
	var old domain.User
	var found bool
	if v.ID > 0 {
		old, found = r.User(v.ID)
	} else if v.LoginName != "" {
		old, found = r.UserByLoginName(v.LoginName)
	}
	if found {
		if v.ID == 0 {
			v.ID = old.ID
		}
		v.CreatedAt = old.CreatedAt
		if strings.TrimSpace(v.PlatformRole) == "" {
			v.PlatformRole = old.PlatformRole
		}
	} else {
		v.CreatedAt = now
	}
	if IsAllowlistedPlatformAdmin(v.LoginName) {
		v.PlatformRole = domain.PlatformRoleAdmin
	}
	v.UpdatedAt = now
	return r.writeUser(v)
}

func (r *UsersRepo) writeUser(v domain.User) error {
	if v.ID > 0 {
		return upsert(r.DB, "users", map[string]any{
			"id": v.ID, "staff_id": v.StaffID, "login_name": v.LoginName, "chinese_name": v.ChineseName,
			"dept_id": v.DeptID, "dept_name": v.DeptName, "platform_role": v.PlatformRole,
			"disabled_at": v.DisabledAt, "disabled_by": v.DisabledBy,
			"created_at": timePtr(v.CreatedAt), "updated_at": timePtr(v.UpdatedAt),
		})
	}
	inserted, err := insertIgnore(r.DB, "users", map[string]any{
		"staff_id": v.StaffID, "login_name": v.LoginName, "chinese_name": v.ChineseName,
		"dept_id": v.DeptID, "dept_name": v.DeptName, "platform_role": v.PlatformRole,
		"created_at": timePtr(v.CreatedAt), "updated_at": timePtr(v.UpdatedAt),
	})
	if err != nil {
		return err
	}
	if inserted {
		return nil
	}
	// The login already exists: adopt that row and refresh it.
	var existing userRow
	if err := r.DB.Where("login_name = ?", v.LoginName).Take(&existing).Error; err != nil {
		return err
	}
	return r.DB.Model(&userRow{}).Where("id = ?", existing.ID).Updates(map[string]any{
		"staff_id": v.StaffID, "chinese_name": v.ChineseName, "dept_id": v.DeptID,
		"dept_name": v.DeptName, "platform_role": v.PlatformRole,
		"updated_at": timePtr(v.UpdatedAt),
	}).Error
}

// IsPlatformAdmin reports whether the login may manage platform-level
// resources. The allowlist wins, so a named owner works even when the user
// row is missing.
func (r *UsersRepo) IsPlatformAdmin(loginName string) bool {
	if IsAllowlistedPlatformAdmin(loginName) {
		return true
	}
	user, ok := r.UserByLoginName(loginName)
	return ok && domain.IsPlatformAdmin(user)
}

// SetUserPlatformRole writes the platform-wide role of an account.
func (r *UsersRepo) SetUserPlatformRole(id int64, role string) error {
	if _, ok := r.User(id); !ok {
		return errors.New("user not found")
	}
	role = strings.TrimSpace(role)
	if role != "" && !strings.EqualFold(role, domain.PlatformRoleAdmin) {
		return errors.New("platform role must be empty or admin")
	}
	return r.DB.Model(&userRow{}).Where("id = ?", id).Updates(map[string]any{
		"platform_role": role,
		"updated_at":    timePtr(time.Now().UTC()),
	}).Error
}

// SetUserDisabled enables or disables an account.
func (r *UsersRepo) SetUserDisabled(id int64, disabled bool, by string) error {
	if _, ok := r.User(id); !ok {
		return errors.New("user not found")
	}
	now := time.Now().UTC()
	values := map[string]any{"updated_at": timePtr(now)}
	if disabled {
		values["disabled_at"] = now
		values["disabled_by"] = by
	} else {
		values["disabled_at"] = nil
		values["disabled_by"] = ""
	}
	return r.DB.Model(&userRow{}).Where("id = ?", id).Updates(values).Error
}

// PlatformAdmins returns the accounts that hold the platform-admin role.
func (r *UsersRepo) PlatformAdmins() []domain.User {
	var rows []userRow
	if err := r.DB.Where("platform_role = ?", domain.PlatformRoleAdmin).Order("login_name ASC").Find(&rows).Error; err != nil {
		return []domain.User{}
	}
	out := make([]domain.User, 0, len(rows))
	for _, row := range rows {
		out = append(out, userFromRow(row))
	}
	return out
}

// AddPlatformAdmin grants the platform-admin role to an account.
func (r *UsersRepo) AddPlatformAdmin(id int64) error {
	return r.SetUserPlatformRole(id, domain.PlatformRoleAdmin)
}

// RemovePlatformAdmin takes the platform-admin role away.
func (r *UsersRepo) RemovePlatformAdmin(id int64) error {
	return r.SetUserPlatformRole(id, "")
}
