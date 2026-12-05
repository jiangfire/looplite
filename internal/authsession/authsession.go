// Package authsession provides the minimal browser-session identity that
// looplite kept after removing the SSO (PaaSID) stack: the signed-cookie User,
// HMAC signing, the guest fallback and local avatar URL helpers. Password
// login, personal access tokens and loopback local login all build on it.
package authsession

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"looplite/internal/domain"
)

// ErrInvalidUsername reports a login name outside [A-Za-z0-9_.-].
var ErrInvalidUsername = errors.New("invalid username")

// User 表示当前登录或降级后的本机账号身份。
type User struct {
	ID              int64     `json:"id"`
	StaffID         int       `json:"staffId"`
	LoginName       string    `json:"loginName"`
	ChineseName     string    `json:"chineseName"`
	DeptID          int       `json:"deptId"`
	DeptName        string    `json:"deptName"`
	IsGuest         bool      `json:"isGuest"`
	IsPlatformAdmin bool      `json:"isPlatformAdmin,omitempty"`
	AuthTime        time.Time `json:"authTime"`
	AvatarURL       string    `json:"avatarUrl,omitempty"`
}

// ToDomain 将会话身份转换为持久化层实体 domain.User。
func (u *User) ToDomain() domain.User {
	if u == nil {
		return domain.User{}
	}
	return domain.User{
		ID:          u.ID,
		StaffID:     u.StaffID,
		LoginName:   u.LoginName,
		ChineseName: u.ChineseName,
		DeptID:      u.DeptID,
		DeptName:    u.DeptName,
	}
}

// Client signs and parses session cookies with one process-wide secret.
type Client struct {
	secret string
}

// NewClientFromEnv builds a session client. LOOPLITE_SESSION_SECRET pins the
// secret across restarts; without it a per-process random secret keeps
// sessions valid until restart.
func NewClientFromEnv() *Client {
	return &Client{secret: SessionSecret()}
}

// SessionSecret resolves the cookie-signing secret.
func SessionSecret() string {
	if secret := strings.TrimSpace(os.Getenv("LOOPLITE_SESSION_SECRET")); secret != "" {
		return secret
	}
	return processSecret
}

// SessionSecretIsPinned reports whether the session secret survives a
// restart. Without a pinned secret every process start invalidates the
// browser sessions of the previous run.
func SessionSecretIsPinned() bool {
	return strings.TrimSpace(os.Getenv("LOOPLITE_SESSION_SECRET")) != ""
}

var processSecret = func() string {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err == nil {
		return hex.EncodeToString(raw)
	}
	return fmt.Sprintf("ephemeral-%d", time.Now().UnixNano())
}()

// SignUser 生成带 HMAC-SHA256 签名的 User 会话字符串，便于安全地存入 Cookie。
func (c *Client) SignUser(u *User) (string, error) { return SignUser(u, c.secret) }

// ParseSignedUser 解析并校验被 SignUser 签名的会话字符串。
func (c *Client) ParseSignedUser(tokenStr string) (*User, error) {
	return ParseSignedUser(tokenStr, c.secret)
}

// SignUser 生成带 HMAC-SHA256 签名的 User 会话字符串，便于安全地存入 Cookie。
func SignUser(u *User, secret string) (string, error) {
	if u == nil {
		return "", errors.New("user is nil")
	}
	payload, err := json.Marshal(u)
	if err != nil {
		return "", err
	}
	b64Payload := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(b64Payload))
	sig := hex.EncodeToString(mac.Sum(nil))
	return fmt.Sprintf("%s.%s", b64Payload, sig), nil
}

// ParseSignedUser 解析并校验被 SignUser 签名的会话字符串。
func ParseSignedUser(tokenStr, secret string) (*User, error) {
	parts := strings.Split(tokenStr, ".")
	if len(parts) != 2 {
		return nil, errors.New("invalid token format")
	}
	b64Payload, sig := parts[0], parts[1]
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(b64Payload))
	expectedSig := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(sig), []byte(expectedSig)) {
		return nil, errors.New("invalid token signature")
	}

	raw, err := base64.RawURLEncoding.DecodeString(b64Payload)
	if err != nil {
		return nil, err
	}
	var u User
	if err := json.Unmarshal(raw, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

// FallbackGuestUser 未登录时的降级访客身份。
func FallbackGuestUser() *User {
	return &User{LoginName: "guest", ChineseName: "访客", IsGuest: true}
}

// NormalizePhotoSpec 把任意请求规格归一化到支持的头像尺寸。
func NormalizePhotoSpec(spec int) int {
	switch {
	case spec <= 0:
		return 100
	case spec <= 74:
		return 48
	case spec <= 125:
		return 100
	case spec <= 300:
		return 150
	default:
		return 500
	}
}

// SanitizeUsername 校验并清理登录名，去除扩展名与首尾空白，防止路径穿越。
func SanitizeUsername(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", ErrInvalidUsername
	}

	// 去除可能携带的 .png / .jpg / .jpeg 扩展名
	lower := strings.ToLower(name)
	for _, ext := range []string{".png", ".jpg", ".jpeg"} {
		if strings.HasSuffix(lower, ext) {
			name = name[:len(name)-len(ext)]
			break
		}
	}
	name = strings.TrimSpace(name)
	if name == "" || strings.Contains(name, "..") || strings.Contains(name, "/") || strings.Contains(name, "\\") {
		return "", ErrInvalidUsername
	}

	for _, r := range name {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.') {
			return "", ErrInvalidUsername
		}
	}

	return name, nil
}

// AvatarURL 返回指定登录名与规格的本地头像相对 API 访问路径。
func AvatarURL(username string, spec int) string {
	cleanName, err := SanitizeUsername(username)
	if err != nil {
		return ""
	}
	normSpec := NormalizePhotoSpec(spec)
	return fmt.Sprintf("/api/auth/photo/%d/%s.png", normSpec, url.PathEscape(cleanName))
}
