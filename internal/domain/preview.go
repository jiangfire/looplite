package domain

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Preview lifecycle states. A preview belongs to a work order: the agent
// uploads the produced artifact, the platform stores it, and a human opens it
// at the manual gate.
const (
	PreviewPending   = "pending"
	PreviewArchiving = "archiving"
	PreviewReady     = "ready"
	PreviewSkipped   = "skipped"
	PreviewFailed    = "failed"
	PreviewExpired   = "expired"
	PreviewDeleting  = "deleting"
	PreviewDeleted   = "deleted"
)

const (
	// PreviewKindStatic is the only supported kind: a static site bundle.
	PreviewKindStatic = "static"
	// PreviewDefaultSourceDir is the directory inside an uploaded bundle that
	// holds the site when the contract does not name one.
	PreviewDefaultSourceDir = "dist"
	// PreviewDefaultIndexFile is the entry document of a static preview.
	PreviewDefaultIndexFile = "index.html"
	// PreviewMaxRetentionSec caps how long a ready preview is kept.
	PreviewMaxRetentionSec = int64(30 * 24 * 3600)
)

// ErrInvalidPreviewBackendURL is returned when a preview session backend URL
// is not a credential-free http(s) origin.
var ErrInvalidPreviewBackendURL = errors.New("preview backendUrl must be an http(s) URL without credentials")

// PreviewID is the stable preview id of a work order: one preview per order.
func PreviewID(workOrderID string) string {
	workOrderID = strings.TrimSpace(workOrderID)
	if workOrderID == "" {
		return "preview"
	}
	return "preview-" + workOrderID
}

// PreviewContract declares what a work order must deliver as a browsable
// preview. It is frozen into the work order when the order is claimed, so a
// later template edit cannot change the acceptance baseline of an open order.
type PreviewContract struct {
	Enabled    bool   `json:"enabled"`
	Kind       string `json:"kind"`                 // static
	SourcePath string `json:"sourcePath,omitempty"` // directory inside the uploaded bundle
	IndexFile  string `json:"indexFile,omitempty"`  // entry document
	// SPAFallback serves index.html for unknown paths, so client-side routes
	// work when the preview is opened through the gateway.
	SPAFallback bool `json:"spaFallback,omitempty"`
	// Required marks the preview as part of the acceptance criteria.
	Required bool `json:"required,omitempty"`
	// RetentionSec is the requested lifetime; it is capped by
	// PreviewMaxRetentionSec.
	RetentionSec int64 `json:"retentionSec,omitempty"`
}

// Static reports whether this contract asks for a static site preview.
func (c *PreviewContract) Static() bool {
	if c == nil || !c.Enabled {
		return false
	}
	kind := strings.TrimSpace(c.Kind)
	return kind == "" || strings.EqualFold(kind, PreviewKindStatic)
}

// Index returns the entry document of the preview.
func (c *PreviewContract) Index() string {
	if c == nil {
		return PreviewDefaultIndexFile
	}
	if name := strings.TrimSpace(c.IndexFile); name != "" {
		return name
	}
	return PreviewDefaultIndexFile
}

// KindOrStatic returns the normalized preview kind.
func (c *PreviewContract) KindOrStatic() string {
	if c == nil || strings.TrimSpace(c.Kind) == "" {
		return PreviewKindStatic
	}
	return strings.TrimSpace(c.Kind)
}

// SourceOrDefault returns the normalized source directory inside the bundle.
func (c *PreviewContract) SourceOrDefault() string {
	if c == nil {
		return PreviewDefaultSourceDir
	}
	if path := strings.TrimSpace(c.SourcePath); path != "" {
		return strings.Trim(strings.ReplaceAll(path, "\\", "/"), "/")
	}
	return PreviewDefaultSourceDir
}

// Retention returns the effective lifetime of the preview.
func (c *PreviewContract) Retention() time.Duration {
	if c == nil {
		return time.Duration(PreviewMaxRetentionSec) * time.Second
	}
	sec := c.RetentionSec
	if sec <= 0 || sec > PreviewMaxRetentionSec {
		sec = PreviewMaxRetentionSec
	}
	return time.Duration(sec) * time.Second
}

// EntryRel is the bundle-relative path of the entry document.
func (c *PreviewContract) EntryRel() string {
	return strings.Trim(c.SourceOrDefault()+"/"+c.Index(), "/")
}

// Normalize fills in the defaults and clamps the retention.
func (c *PreviewContract) Normalize() {
	if c == nil || !c.Enabled {
		return
	}
	c.Kind = c.KindOrStatic()
	c.SourcePath = c.SourceOrDefault()
	c.IndexFile = c.Index()
	if c.RetentionSec <= 0 || c.RetentionSec > PreviewMaxRetentionSec {
		c.RetentionSec = PreviewMaxRetentionSec
	}
}

// Validate rejects a contract the platform cannot serve.
func (c *PreviewContract) Validate() error {
	if c == nil || !c.Enabled {
		return nil
	}
	c.Normalize()
	if !c.Static() {
		return fmt.Errorf("preview supports static sites only, got %q", c.Kind)
	}
	if strings.Contains(c.SourcePath, "..") || strings.HasPrefix(c.SourcePath, "/") {
		return fmt.Errorf("preview sourcePath %q is invalid", c.SourcePath)
	}
	return nil
}

// NormalizePreviewBackendURL accepts an empty value or an http(s) URL without
// credentials. The backend is chosen when a preview session is opened, not
// stored on the work order.
func NormalizePreviewBackendURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", ErrInvalidPreviewBackendURL
	}
	u.Fragment = ""
	return u.String(), nil
}

// WorkOrderPreview is the durable metadata of a delivered preview. The bundle
// itself lives in the blob store, never in the work order row.
type WorkOrderPreview struct {
	ID          string `json:"id"`
	WorkOrderID string `json:"workOrderId"`
	ProjectID   string `json:"projectId,omitempty"`
	Kind        string `json:"kind"`
	Status      string `json:"status"`
	SourcePath  string `json:"sourcePath,omitempty"`
	// StorageKey addresses the compressed bundle in the blob store.
	StorageKey     string `json:"storageKey,omitempty"`
	ContentSHA256  string `json:"contentSha256,omitempty"`
	CompressedSize int64  `json:"compressedSize,omitempty"`
	ExpandedSize   int64  `json:"expandedSize,omitempty"`
	FileCount      int    `json:"fileCount,omitempty"`
	EntryFile      string `json:"entryFile,omitempty"`
	SPAFallback    bool   `json:"spaFallback,omitempty"`
	BackendURL     string `json:"backendUrl,omitempty"`
	ErrorText      string `json:"errorText,omitempty"`
	// UploadTokenHash authenticates the agent upload of the bundle. Only the
	// hash is stored.
	UploadTokenHash string    `json:"-"`
	UploadMaxBytes  int64     `json:"-"`
	UploadExpiresAt time.Time `json:"-"`
	LastAccessedAt  time.Time `json:"lastAccessedAt,omitempty"`
	ExpiresAt       time.Time `json:"expiresAt,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// ActiveHold reports whether the preview is still being produced.
func (p WorkOrderPreview) ActiveHold() bool {
	switch p.Status {
	case PreviewPending, PreviewArchiving:
		return true
	default:
		return false
	}
}

// Serveable reports whether the preview can be opened right now.
func (p WorkOrderPreview) Serveable() bool {
	return p.Status == PreviewReady && strings.TrimSpace(p.StorageKey) != ""
}

// PreviewSession is a short-lived access grant for /preview/{token}/.
// The database stores only the token hash. BackendURL is chosen when the
// session is created so a reviewer can point the preview at a backend without
// storing it on the work order.
type PreviewSession struct {
	ID             string    `json:"id"`
	PreviewID      string    `json:"previewId"`
	TokenHash      string    `json:"-"`
	BackendURL     string    `json:"backendUrl,omitempty"`
	ExpiresAt      time.Time `json:"expiresAt"`
	CreatedAt      time.Time `json:"createdAt"`
	LastAccessedAt time.Time `json:"lastAccessedAt,omitempty"`
	RevokedAt      time.Time `json:"revokedAt,omitempty"`
}

// Live reports whether the session may still be used at the given time.
func (s PreviewSession) Live(now time.Time) bool {
	if !s.RevokedAt.IsZero() {
		return false
	}
	return s.ExpiresAt.IsZero() || !s.ExpiresAt.Before(now)
}
