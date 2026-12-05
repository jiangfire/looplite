package domain

import (
	"strings"
	"time"
)

// PlatformRoleAdmin is the platform-wide role that may manage platform-level
// resources such as generic templates and shared assets.
const PlatformRoleAdmin = "admin"

// User is the account that owns resources and reviews work orders. It holds
// identity only: the platform stores no vendor credential here. Per-user CLI
// configuration lives in the resource repository as opaque, versioned content.
type User struct {
	ID          int64  `json:"id"`
	StaffID     int    `json:"staffId"`
	LoginName   string `json:"loginName"`
	ChineseName string `json:"chineseName"`
	DeptID      int    `json:"deptId"`
	DeptName    string `json:"deptName"`
	// PlatformRole is a platform-wide role, independent of project membership.
	// "admin" may edit platform-level templates; empty is a regular user.
	PlatformRole string `json:"platformRole,omitempty"`
	// DisabledAt is set while a platform administrator has 停用 the account:
	// it cannot sign in and its sessions and API tokens stop working. Its
	// data is kept, and 启用 restores access.
	DisabledAt *time.Time `json:"disabledAt,omitempty"`
	DisabledBy string     `json:"disabledBy,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

// Disabled reports whether the account has been 停用.
func (u User) Disabled() bool { return u.DisabledAt != nil && !u.DisabledAt.IsZero() }

// IsPlatformAdmin reports whether the user holds the platform-admin role.
func IsPlatformAdmin(u User) bool {
	return strings.EqualFold(strings.TrimSpace(u.PlatformRole), PlatformRoleAdmin)
}

// PublicUser returns the user without fields that must never leave the
// platform. The identity fields are all that remain today; the helper keeps
// the call sites uniform for later additions.
func PublicUser(u User) User {
	return u
}

// APIToken is a personal access token. The platform stores the hash for
// verification and, when a credential key is configured, the sealed token so
// the owner can read it back once.
type APIToken struct {
	ID          string `json:"id"`
	UserID      int64  `json:"userId"`
	Name        string `json:"name"`
	Prefix      string `json:"prefix"`
	TokenHash   string `json:"-"`
	SealedToken string `json:"-"`
	// Retrievable reports whether the sealed token can be shown again.
	Retrievable bool       `json:"retrievable,omitempty"`
	LastUsedAt  *time.Time `json:"lastUsedAt,omitempty"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	RevokedAt   *time.Time `json:"revokedAt,omitempty"`
}
