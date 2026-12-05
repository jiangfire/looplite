// Package authsession provides the minimal browser-session identity that
// looplite kept after removing the SSO (PaaSID) stack: the signed-cookie User
// and HMAC signing. Password login and personal access tokens build on it.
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
	"os"
	"strings"
	"time"

	"looplite/internal/domain"
)

// User 表示当前登录的本机账号身份。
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
