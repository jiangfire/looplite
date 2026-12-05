package preview

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"looplite/internal/domain"
)

// Service stores the bundle a work order delivers, serves it to a reviewer and
// expires it when its retention runs out.
type Service struct {
	repo  Repository
	store Store
	cfg   Config
	now   Clock

	routedMu sync.Mutex
	routed   map[string]bool
}

// NewService builds the preview service. A nil store falls back to the
// database-backed blob store.
func NewService(st Repository, store Store, cfg Config) *Service {
	if store == nil {
		store = NewDBStore(st)
	}
	return &Service{repo: st, store: store, cfg: cfg, now: utcNow}
}

// Enabled reports whether the preview service can be used.
func (s *Service) Enabled() bool { return s != nil }

// Config returns the effective policy.
func (s *Service) Config() Config {
	if s == nil {
		return Config{}
	}
	return s.cfg
}

func (s *Service) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return utcNow()
}

func (s *Service) limits() Limits {
	return Limits{MaxFiles: s.cfg.MaxFiles, MaxCompressed: s.cfg.MaxCompressed, MaxExpanded: s.cfg.MaxExpanded}
}

// BeginUpload opens an upload slot for the preview of a work order. It
// returns the preview and the one-time token the agent has to present. An
// upload that is already running is left alone: the caller gets the token of
// the running upload.
func (s *Service) BeginUpload(order domain.WorkOrder, contract *domain.PreviewContract) (domain.WorkOrderPreview, string, error) {
	if !s.Enabled() {
		return domain.WorkOrderPreview{}, "", errors.New("preview service is disabled")
	}
	if err := contract.Validate(); err != nil {
		return domain.WorkOrderPreview{}, "", err
	}
	now := s.clock()
	preview := domain.WorkOrderPreview{
		ID:          domain.PreviewID(order.ID),
		WorkOrderID: order.ID,
		ProjectID:   order.ProjectID,
		Kind:        contract.KindOrStatic(),
		Status:      domain.PreviewPending,
		SourcePath:  contract.SourceOrDefault(),
		EntryFile:   contract.Index(),
		SPAFallback: contract.SPAFallback,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if existing, ok := s.repo.PreviewByWorkOrder(order.ID); ok {
		switch existing.Status {
		case domain.PreviewArchiving:
			// An upload is already running; hand out its token again.
			return existing, "", nil
		case domain.PreviewReady:
			// The bundle is already stored. A new upload replaces it.
		}
		preview = existing
		preview.Status = domain.PreviewPending
		preview.SourcePath = contract.SourceOrDefault()
		preview.EntryFile = contract.Index()
		preview.SPAFallback = contract.SPAFallback
		preview.ErrorText = ""
		preview.StorageKey = ""
		preview.ContentSHA256 = ""
		preview.CompressedSize = 0
		preview.ExpandedSize = 0
		preview.FileCount = 0
		preview.ExpiresAt = time.Time{}
		preview.CreatedAt = now
		preview.UpdatedAt = now
	}
	token, hash, err := newOpaqueToken()
	if err != nil {
		return domain.WorkOrderPreview{}, "", err
	}
	preview.UploadTokenHash = hash
	preview.UploadMaxBytes = s.cfg.MaxCompressed
	preview.UploadExpiresAt = now.Add(s.cfg.UploadTimeout)
	if err := s.repo.PutPreview(preview); err != nil {
		return domain.WorkOrderPreview{}, "", err
	}
	return preview, token, nil
}

// AcceptUpload receives the bundle the agent uploaded and stores it.
func (s *Service) AcceptUpload(ctx context.Context, previewID, token string, body io.Reader) error {
	preview, ok := s.repo.Preview(previewID)
	if !ok {
		return errors.New("preview not found")
	}
	if preview.UploadTokenHash == "" || !tokenHashEqual(token, preview.UploadTokenHash) {
		return errors.New("preview upload token mismatch")
	}
	now := s.clock()
	if !preview.UploadExpiresAt.IsZero() && now.After(preview.UploadExpiresAt) {
		return errors.New("preview upload token expired")
	}
	claimed, ok, err := s.repo.ClaimPreviewUpload(preview.ID, now)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("preview is not accepting uploads")
	}
	preview = claimed
	tmp, err := os.CreateTemp("", "preview-upload-*.tar.zst")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()
	limited := &countWriter{w: tmp, limit: preview.UploadMaxBytes}
	if limited.limit <= 0 {
		limited.limit = s.cfg.MaxCompressed
	}
	if _, err := io.Copy(limited, body); err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	result, err := InspectTarZst(tmp, preview.EntryFile, s.limits())
	if err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := s.store.Put(ctx, result.StorageKey, tmp, result.CompressedSize, result.SHA256); err != nil {
		return err
	}
	return s.markReady(preview, result)
}

// markReady records the stored bundle as the ready preview of its work order.
func (s *Service) markReady(preview domain.WorkOrderPreview, result Result) error {
	now := s.clock()
	retention := s.cfg.DefaultRetention
	if retention <= 0 || retention > MaxRetention {
		retention = DefaultRetention
	}
	preview.Status = domain.PreviewReady
	preview.StorageKey = result.StorageKey
	preview.ContentSHA256 = result.SHA256
	preview.CompressedSize = result.CompressedSize
	preview.ExpandedSize = result.ExpandedSize
	preview.FileCount = result.FileCount
	preview.EntryFile = result.EntryFile
	preview.ErrorText = ""
	preview.UploadTokenHash = ""
	preview.ExpiresAt = now.Add(retention)
	preview.UpdatedAt = now
	ok, err := s.repo.MarkPreviewReadyIfArchiving(preview)
	if err != nil {
		return err
	}
	if !ok {
		return ErrPreviewGone
	}
	return nil
}

// Skip records that the work order produced no preview.
func (s *Service) Skip(order domain.WorkOrder, reason string) {
	if !s.Enabled() {
		return
	}
	now := s.clock()
	reason = clipPreviewError(reason)
	if reason == "" {
		reason = "工单没有产出预览"
	}
	preview := domain.WorkOrderPreview{
		ID:          domain.PreviewID(order.ID),
		WorkOrderID: order.ID,
		ProjectID:   order.ProjectID,
		Kind:        domain.PreviewKindStatic,
		Status:      domain.PreviewSkipped,
		ErrorText:   reason,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if existing, ok := s.repo.PreviewByWorkOrder(order.ID); ok {
		switch existing.Status {
		case domain.PreviewReady, domain.PreviewSkipped, domain.PreviewDeleted, domain.PreviewDeleting, domain.PreviewExpired:
			return
		}
		preview = existing
		preview.Status = domain.PreviewSkipped
		preview.ErrorText = reason
		preview.UploadTokenHash = ""
		preview.UpdatedAt = now
	}
	if err := s.repo.PutPreview(preview); err != nil {
		log.Printf("preview skip %s: %v", order.ID, err)
	}
}

// Fail records that producing the preview failed.
func (s *Service) Fail(preview domain.WorkOrderPreview, err error) {
	if err == nil || errors.Is(err, ErrPreviewBusy) || errors.Is(err, ErrPreviewGone) {
		return
	}
	msg := clipPreviewError(err.Error())
	ok, putErr := s.repo.FailPreviewIfOpen(preview.ID, msg, s.clock())
	if putErr != nil {
		log.Printf("preview fail persist %s: %v", preview.ID, putErr)
		return
	}
	if !ok {
		return
	}
}

// Reconcile expires the previews whose retention ran out.
func (s *Service) Reconcile() {
	if !s.Enabled() {
		return
	}
	now := s.clock()
	for _, preview := range s.repo.ExpiredReadyPreviews(now) {
		s.expire(preview)
	}
}

func (s *Service) expire(preview domain.WorkOrderPreview) {
	preview.Status = domain.PreviewDeleting
	preview.UpdatedAt = s.clock()
	_ = s.repo.PutPreview(preview)
	if preview.StorageKey != "" {
		if n, err := s.repo.CountReadyStorageKey(preview.StorageKey); err == nil && n == 0 {
			_ = s.store.Delete(context.Background(), preview.StorageKey)
		}
	}
	preview.Status = domain.PreviewExpired
	preview.StorageKey = ""
	_ = s.repo.PutPreview(preview)
}

// CreateSession opens an access grant for a ready preview and returns the
// session together with the address it can be opened at.
func (s *Service) CreateSession(preview domain.WorkOrderPreview, req *http.Request, backendURL string) (domain.PreviewSession, string, error) {
	if !preview.Serveable() {
		return domain.PreviewSession{}, "", errors.New("preview is not ready")
	}
	if strings.TrimSpace(backendURL) == "" && strings.TrimSpace(preview.BackendURL) != "" {
		backendURL = strings.TrimSpace(preview.BackendURL)
	}
	backendURL, err := domain.NormalizePreviewBackendURL(backendURL)
	if err != nil {
		return domain.PreviewSession{}, "", err
	}
	token, hash, err := newOpaqueToken()
	if err != nil {
		return domain.PreviewSession{}, "", err
	}
	now := s.clock()
	session := domain.PreviewSession{
		PreviewID:  preview.ID,
		TokenHash:  hash,
		BackendURL: backendURL,
		ExpiresAt:  now.Add(s.cfg.SessionTTL),
		CreatedAt:  now,
	}
	if err := s.repo.PutPreviewSession(session); err != nil {
		return domain.PreviewSession{}, "", err
	}
	stored, ok := s.repo.PreviewSessionByTokenHash(hash)
	if ok {
		session = stored
	}
	_ = s.repo.MarkPreviewAccessed(preview.ID, now)
	return session, s.PublicURL(token, req), nil
}

// SetPreviewBackend points the preview and its live sessions at a backend.
func (s *Service) SetPreviewBackend(previewID, backendURL string) (domain.WorkOrderPreview, error) {
	preview, ok := s.repo.Preview(previewID)
	if !ok {
		return domain.WorkOrderPreview{}, ErrPreviewNotFound
	}
	normalized, err := domain.NormalizePreviewBackendURL(backendURL)
	if err != nil {
		return domain.WorkOrderPreview{}, err
	}
	if err := s.repo.UpdatePreviewBackendURL(preview.ID, normalized); err != nil {
		return domain.WorkOrderPreview{}, err
	}
	preview.BackendURL = normalized
	return preview, nil
}

// LookupSession resolves an access token into the session and the preview it
// grants access to.
func (s *Service) LookupSession(token string) (domain.PreviewSession, domain.WorkOrderPreview, bool) {
	hash := hashToken(token)
	session, ok := s.repo.PreviewSessionByTokenHash(hash)
	if !ok || !session.Live(s.clock()) {
		return domain.PreviewSession{}, domain.WorkOrderPreview{}, false
	}
	preview, ok := s.repo.Preview(session.PreviewID)
	if !ok || !preview.Serveable() {
		return domain.PreviewSession{}, domain.WorkOrderPreview{}, false
	}
	return session, preview, true
}

// RenewSession extends an access grant and records the use.
func (s *Service) RenewSession(session domain.PreviewSession) {
	now := s.clock()
	_ = s.repo.TouchPreviewSession(session.ID, now.Add(s.cfg.SessionTTL), now)
	_ = s.repo.MarkPreviewAccessed(session.PreviewID, now)
}

// RevokeSession ends an access grant.
func (s *Service) RevokeSession(id string) error {
	return s.repo.RevokePreviewSession(id, s.clock())
}

// DeletePreview removes a preview and the bundle behind it.
func (s *Service) DeletePreview(preview domain.WorkOrderPreview) error {
	preview.Status = domain.PreviewDeleting
	if err := s.repo.PutPreview(preview); err != nil {
		return err
	}
	if preview.StorageKey != "" {
		if n, err := s.repo.CountReadyStorageKey(preview.StorageKey); err == nil && n == 0 {
			_ = s.store.Delete(context.Background(), preview.StorageKey)
		}
	}
	return s.repo.DeletePreview(preview.ID)
}

// DeleteForWorkOrder removes the preview of a work order.
func (s *Service) DeleteForWorkOrder(workOrderID string) error {
	if !s.Enabled() {
		return nil
	}
	preview, ok := s.repo.PreviewByWorkOrder(workOrderID)
	if !ok {
		return nil
	}
	return s.DeletePreview(preview)
}

// PublicURL returns the address a preview session is served at.
func (s *Service) PublicURL(token string, req *http.Request) string {
	scheme, host := s.publicOrigin(req)
	return scheme + "://" + host + PreviewBasePath(token) + "/"
}

func (s *Service) publicOrigin(req *http.Request) (scheme, host string) {
	scheme = s.cfg.PublicScheme
	if scheme == "" {
		scheme = "https"
	}
	if req != nil {
		if proto := strings.TrimSpace(req.Header.Get("X-Forwarded-Proto")); proto != "" {
			scheme = strings.TrimSpace(strings.Split(proto, ",")[0])
		} else if req.TLS == nil {
			scheme = "http"
		}
	}
	host = strings.TrimSpace(s.cfg.PublicHost)
	if host == "" && req != nil {
		host = req.Host
	}
	if host == "" {
		host = "127.0.0.1"
	}
	return scheme, host
}

// newOpaqueToken returns a fresh token and the hash it is stored as.
func newOpaqueToken() (plain, hash string, err error) {
	raw := make([]byte, 16)
	if _, err = rand.Read(raw); err != nil {
		return "", "", err
	}
	plain = hex.EncodeToString(raw)
	return plain, hashToken(plain), nil
}

func hashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

func tokenHashEqual(plain, hash string) bool {
	return hashToken(plain) == hash
}

// clipPreviewError shortens an error message so it fits the preview row.
func clipPreviewError(msg string) string {
	msg = strings.TrimSpace(msg)
	if len(msg) > 800 {
		return msg[:800]
	}
	return msg
}
