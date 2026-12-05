package repo

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"looplite/internal/domain"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func previewFromRow(row workOrderPreviewRow) domain.WorkOrderPreview {
	p := domain.WorkOrderPreview{
		ID:              row.ID,
		WorkOrderID:     row.WorkOrderID,
		ProjectID:       row.ProjectID,
		Kind:            row.Kind,
		Status:          row.Status,
		SourcePath:      row.SourcePath,
		StorageKey:      row.StorageKey,
		ContentSHA256:   row.ContentSHA256,
		CompressedSize:  row.CompressedSize,
		ExpandedSize:    row.ExpandedSize,
		FileCount:       row.FileCount,
		EntryFile:       row.EntryFile,
		SPAFallback:     row.SPAFallback,
		BackendURL:      row.BackendURL,
		ErrorText:       row.ErrorText,
		UploadTokenHash: row.UploadTokenHash,
		UploadMaxBytes:  row.UploadMaxBytes,
	}
	if row.UploadExpiresAt != nil {
		p.UploadExpiresAt = *row.UploadExpiresAt
	}
	if row.LastAccessedAt != nil {
		p.LastAccessedAt = *row.LastAccessedAt
	}
	if row.ExpiresAt != nil {
		p.ExpiresAt = *row.ExpiresAt
	}
	if row.Created != nil {
		p.CreatedAt = *row.Created
	}
	if row.Updated != nil {
		p.UpdatedAt = *row.Updated
	}
	return p
}

func previewRowValues(p domain.WorkOrderPreview) map[string]any {
	return map[string]any{
		"id":                p.ID,
		"work_order_id":     p.WorkOrderID,
		"project_id":        p.ProjectID,
		"kind":              p.Kind,
		"status":            p.Status,
		"source_path":       p.SourcePath,
		"storage_key":       p.StorageKey,
		"content_sha256":    p.ContentSHA256,
		"compressed_size":   p.CompressedSize,
		"expanded_size":     p.ExpandedSize,
		"file_count":        p.FileCount,
		"entry_file":        p.EntryFile,
		"spa_fallback":      p.SPAFallback,
		"backend_url":       p.BackendURL,
		"error_text":        p.ErrorText,
		"upload_token_hash": p.UploadTokenHash,
		"upload_max_bytes":  p.UploadMaxBytes,
		"upload_expires_at": timePtr(p.UploadExpiresAt),
		"last_accessed_at":  timePtr(p.LastAccessedAt),
		"expires_at":        timePtr(p.ExpiresAt),
		"created_at":        timePtr(p.CreatedAt),
		"updated_at":        timePtr(p.UpdatedAt),
	}
}

// PutPreview writes the preview row of a work order.
func (r *PreviewsRepo) PutPreview(p domain.WorkOrderPreview) error {
	if strings.TrimSpace(p.ID) == "" {
		p.ID = NewPreviewID(p.WorkOrderID)
	}
	now := time.Now().UTC()
	if p.CreatedAt.IsZero() {
		p.CreatedAt = now
	}
	p.UpdatedAt = now
	return upsert(r.DB, "work_order_previews", previewRowValues(p))
}

// ClaimPreviewUpload atomically moves a pending preview to archiving. Only one
// caller wins, so two concurrent uploads cannot both store a bundle.
func (r *PreviewsRepo) ClaimPreviewUpload(id string, now time.Time) (domain.WorkOrderPreview, bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return domain.WorkOrderPreview{}, false, nil
	}
	result := r.DB.Model(&workOrderPreviewRow{}).
		Where("id = ? AND status = ?", id, domain.PreviewPending).
		Updates(map[string]any{
			"status":     domain.PreviewArchiving,
			"error_text": "",
			"updated_at": now.UTC(),
		})
	if result.Error != nil {
		return domain.WorkOrderPreview{}, false, result.Error
	}
	if result.RowsAffected != 1 {
		return domain.WorkOrderPreview{}, false, nil
	}
	preview, ok := r.Preview(id)
	return preview, ok, nil
}

// MarkPreviewReadyIfArchiving writes the ready payload only from archiving.
// A concurrent failure therefore cannot be overwritten by a stale success.
func (r *PreviewsRepo) MarkPreviewReadyIfArchiving(p domain.WorkOrderPreview) (bool, error) {
	now := time.Now().UTC()
	p.Status = domain.PreviewReady
	p.UpdatedAt = now
	p.ErrorText = ""
	p.UploadTokenHash = ""
	values := previewRowValues(p)
	delete(values, "id")
	delete(values, "work_order_id")
	delete(values, "created_at")
	result := r.DB.Model(&workOrderPreviewRow{}).
		Where("id = ? AND status = ?", p.ID, domain.PreviewArchiving).
		Updates(values)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

// FailPreviewIfOpen records a failure only while the preview is still pending
// or archiving. Ready, expired and deleted rows stay untouched.
func (r *PreviewsRepo) FailPreviewIfOpen(id, errText string, now time.Time) (bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return false, nil
	}
	result := r.DB.Model(&workOrderPreviewRow{}).
		Where("id = ? AND status IN ?", id, []string{domain.PreviewPending, domain.PreviewArchiving}).
		Updates(map[string]any{
			"status":            domain.PreviewFailed,
			"error_text":        errText,
			"upload_token_hash": "",
			"updated_at":        now.UTC(),
		})
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

// Preview returns the preview with the given id.
func (r *PreviewsRepo) Preview(id string) (domain.WorkOrderPreview, bool) {
	var row workOrderPreviewRow
	if err := r.DB.Where("id = ?", id).Take(&row).Error; err != nil {
		return domain.WorkOrderPreview{}, false
	}
	return previewFromRow(row), true
}

// PreviewByWorkOrder returns the preview of one work order.
func (r *PreviewsRepo) PreviewByWorkOrder(workOrderID string) (domain.WorkOrderPreview, bool) {
	var row workOrderPreviewRow
	if err := r.DB.Where("work_order_id = ?", workOrderID).Take(&row).Error; err != nil {
		return domain.WorkOrderPreview{}, false
	}
	return previewFromRow(row), true
}

// PreviewsByStatus returns every preview in the given state.
func (r *PreviewsRepo) PreviewsByStatus(status string) []domain.WorkOrderPreview {
	var rows []workOrderPreviewRow
	if err := r.DB.Where("status = ?", status).Find(&rows).Error; err != nil {
		return nil
	}
	out := make([]domain.WorkOrderPreview, 0, len(rows))
	for _, row := range rows {
		out = append(out, previewFromRow(row))
	}
	return out
}

// ExpiredReadyPreviews returns the previews whose retention has run out.
func (r *PreviewsRepo) ExpiredReadyPreviews(now time.Time) []domain.WorkOrderPreview {
	var rows []workOrderPreviewRow
	if err := r.DB.Where("status = ? AND expires_at IS NOT NULL AND expires_at <= ?", domain.PreviewReady, now).
		Find(&rows).Error; err != nil {
		return nil
	}
	out := make([]domain.WorkOrderPreview, 0, len(rows))
	for _, row := range rows {
		out = append(out, previewFromRow(row))
	}
	return out
}

// ReadyPreviewsByStorageKey returns the ready previews that share a bundle.
func (r *PreviewsRepo) ReadyPreviewsByStorageKey(key string) []domain.WorkOrderPreview {
	var rows []workOrderPreviewRow
	if err := r.DB.Where("storage_key = ? AND status = ?", key, domain.PreviewReady).Find(&rows).Error; err != nil {
		return nil
	}
	out := make([]domain.WorkOrderPreview, 0, len(rows))
	for _, row := range rows {
		out = append(out, previewFromRow(row))
	}
	return out
}

// MarkPreviewAccessed records that a preview was opened.
func (r *PreviewsRepo) MarkPreviewAccessed(id string, now time.Time) error {
	return r.DB.Model(&workOrderPreviewRow{}).Where("id = ?", id).Updates(map[string]any{
		"last_accessed_at": now, "updated_at": now,
	}).Error
}

// UpdatePreviewBackendURL points the preview and its live sessions at a
// backend.
func (r *PreviewsRepo) UpdatePreviewBackendURL(id, backendURL string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("empty preview id")
	}
	backendURL = strings.TrimSpace(backendURL)
	now := time.Now().UTC()
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&workOrderPreviewRow{}).
			Where("id = ?", id).
			Updates(map[string]any{
				"backend_url": backendURL,
				"updated_at":  now,
			}).Error; err != nil {
			return err
		}
		return tx.Model(&previewSessionRow{}).
			Where("preview_id = ? AND revoked_at IS NULL", id).
			Update("backend_url", backendURL).Error
	})
}

func sessionFromRow(row previewSessionRow) domain.PreviewSession {
	s := domain.PreviewSession{ID: row.ID, PreviewID: row.PreviewID, TokenHash: row.TokenHash, BackendURL: row.BackendURL}
	if row.ExpiresAt != nil {
		s.ExpiresAt = *row.ExpiresAt
	}
	if row.Created != nil {
		s.CreatedAt = *row.Created
	}
	if row.LastAccessedAt != nil {
		s.LastAccessedAt = *row.LastAccessedAt
	}
	if row.RevokedAt != nil {
		s.RevokedAt = *row.RevokedAt
	}
	return s
}

// PutPreviewSession writes a preview access grant.
func (r *PreviewsRepo) PutPreviewSession(s domain.PreviewSession) error {
	if strings.TrimSpace(s.ID) == "" {
		raw := make([]byte, 8)
		if _, err := rand.Read(raw); err != nil {
			return err
		}
		s.ID = "ps-" + hex.EncodeToString(raw)
	}
	now := time.Now().UTC()
	if s.CreatedAt.IsZero() {
		s.CreatedAt = now
	}
	return upsert(r.DB, "preview_sessions", map[string]any{
		"id": s.ID, "preview_id": s.PreviewID, "token_hash": s.TokenHash, "backend_url": s.BackendURL,
		"expires_at": timePtr(s.ExpiresAt), "created_at": timePtr(s.CreatedAt),
		"last_accessed_at": timePtr(s.LastAccessedAt), "revoked_at": timePtr(s.RevokedAt),
	})
}

// PreviewSessionByTokenHash finds the session a token belongs to.
func (r *PreviewsRepo) PreviewSessionByTokenHash(hash string) (domain.PreviewSession, bool) {
	var row previewSessionRow
	if err := r.DB.Where("token_hash = ?", hash).Take(&row).Error; err != nil {
		return domain.PreviewSession{}, false
	}
	return sessionFromRow(row), true
}

// PreviewSession returns the session with the given id.
func (r *PreviewsRepo) PreviewSession(id string) (domain.PreviewSession, bool) {
	var row previewSessionRow
	if err := r.DB.Where("id = ?", id).Take(&row).Error; err != nil {
		return domain.PreviewSession{}, false
	}
	return sessionFromRow(row), true
}

// RevokePreviewSession ends a session.
func (r *PreviewsRepo) RevokePreviewSession(id string, now time.Time) error {
	return r.DB.Model(&previewSessionRow{}).Where("id = ?", id).Updates(map[string]any{
		"revoked_at": now,
	}).Error
}

// TouchPreviewSession extends the lifetime of a session and records the use.
func (r *PreviewsRepo) TouchPreviewSession(id string, expiresAt, accessedAt time.Time) error {
	return r.DB.Model(&previewSessionRow{}).Where("id = ?", id).Updates(map[string]any{
		"expires_at": timePtr(expiresAt), "last_accessed_at": timePtr(accessedAt),
	}).Error
}

// DeletePreview removes a preview and the sessions that grant access to it.
func (r *PreviewsRepo) DeletePreview(id string) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("preview_id = ?", id).Delete(&previewSessionRow{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&workOrderPreviewRow{}).Error
	})
}

// NewPreviewID is the preview id of one work order.
func NewPreviewID(workOrderID string) string {
	return domain.PreviewID(workOrderID)
}

// CountReadyStorageKey counts the ready previews that share a bundle.
func (r *PreviewsRepo) CountReadyStorageKey(key string) (int64, error) {
	var n int64
	err := r.DB.Model(&workOrderPreviewRow{}).
		Where("storage_key = ? AND status = ?", key, domain.PreviewReady).Count(&n).Error
	return n, err
}

// PutPreviewBlob stores a bundle by its content hash.
func (r *PreviewsRepo) PutPreviewBlob(sha256Hex string, content []byte) error {
	sha256Hex = strings.ToLower(strings.TrimSpace(sha256Hex))
	if len(sha256Hex) != 64 {
		return fmt.Errorf("invalid preview blob sha256")
	}
	now := time.Now().UTC()
	row := previewBlobRow{SHA256: sha256Hex, Content: content, Size: int64(len(content)), Created: &now}
	return r.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
}

// PreviewBlob returns the stored bundle with the given content hash.
func (r *PreviewsRepo) PreviewBlob(sha256Hex string) ([]byte, int64, bool) {
	var row previewBlobRow
	if err := r.DB.Where("sha256 = ?", strings.ToLower(strings.TrimSpace(sha256Hex))).Take(&row).Error; err != nil {
		return nil, 0, false
	}
	return row.Content, row.Size, true
}

// DeletePreviewBlob removes a stored bundle.
func (r *PreviewsRepo) DeletePreviewBlob(sha256Hex string) error {
	return r.DB.Where("sha256 = ?", strings.ToLower(strings.TrimSpace(sha256Hex))).Delete(&previewBlobRow{}).Error
}

// PreviewNotFound reports that a work order has no preview.
func PreviewNotFound(workOrderID string) error {
	return fmt.Errorf("preview for work order %s not found", workOrderID)
}
