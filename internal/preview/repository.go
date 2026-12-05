package preview

import (
	"time"

	"looplite/internal/domain"
)

// Repository is the persistence the preview service needs; *repo.Store
// satisfies it. Depending on an interface keeps the database layer (gorm and
// the SQLite driver) out of the packages that only embed the preview bundle.
type Repository interface {
	BlobRepository
	PutPreview(p domain.WorkOrderPreview) error
	ClaimPreviewUpload(id string, now time.Time) (domain.WorkOrderPreview, bool, error)
	MarkPreviewReadyIfArchiving(p domain.WorkOrderPreview) (bool, error)
	FailPreviewIfOpen(id, errText string, now time.Time) (bool, error)
	Preview(id string) (domain.WorkOrderPreview, bool)
	PreviewByWorkOrder(workOrderID string) (domain.WorkOrderPreview, bool)
	PreviewsByStatus(status string) []domain.WorkOrderPreview
	ExpiredReadyPreviews(now time.Time) []domain.WorkOrderPreview
	MarkPreviewAccessed(id string, now time.Time) error
	UpdatePreviewBackendURL(id, backendURL string) error
	PutPreviewSession(s domain.PreviewSession) error
	PreviewSessionByTokenHash(hash string) (domain.PreviewSession, bool)
	RevokePreviewSession(id string, now time.Time) error
	TouchPreviewSession(id string, expiresAt, accessedAt time.Time) error
	DeletePreview(id string) error
	CountReadyStorageKey(key string) (int64, error)
}

// BlobRepository stores content-addressed preview bundles.
type BlobRepository interface {
	PutPreviewBlob(sha256Hex string, content []byte) error
	PreviewBlob(sha256Hex string) ([]byte, int64, bool)
	DeletePreviewBlob(sha256Hex string) error
}
