package preview

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"looplite/internal/domain"
	"looplite/internal/repo"
)

// casPolicy is the preview policy the compare-and-swap tests run under.
func casPolicy() Config {
	return Config{
		PublicScheme:     "http",
		DefaultRetention: time.Hour,
		MaxFiles:         20,
		MaxCompressed:    1 << 20,
		MaxExpanded:      1 << 20,
	}
}

// casBundle builds a valid tar.zst that carries an entry document.
func casBundle(t *testing.T) []byte {
	t.Helper()
	workspace := t.TempDir()
	dist := filepath.Join(workspace, "dist")
	if err := os.MkdirAll(dist, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("<html>ready</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	limits := Limits{MaxFiles: 10, MaxCompressed: 1 << 20, MaxExpanded: 1 << 20}
	if _, err := ArchiveDir(workspace, "dist", "index.html", limits, &buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// A failure that arrives after the bundle was stored must not undo the
// ready state of the preview.
func TestFailureDoesNotDowngradeReadyPreview(t *testing.T) {
	db, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	svc := NewService(db, NewDBStore(db), casPolicy())

	preview := domain.WorkOrderPreview{
		ID:          "cas-ready",
		WorkOrderID: "order-cas-ready",
		Kind:        domain.PreviewKindStatic,
		Status:      domain.PreviewReady,
		SourcePath:  "dist",
		EntryFile:   "index.html",
		StorageKey:  "abc",
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}
	if err := db.PutPreview(preview); err != nil {
		t.Fatal(err)
	}
	svc.Fail(preview, errors.New("stale archiver"))

	got, ok := db.Preview(preview.ID)
	if !ok || got.Status != domain.PreviewReady {
		t.Fatalf("ready preview was downgraded: %+v", got)
	}
}

// Only one of two concurrent uploads may store a bundle: the claim moves the
// preview from pending to archiving, and the second writer loses the race.
func TestConcurrentUploadStoresOneBundle(t *testing.T) {
	db, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	svc := NewService(db, NewDBStore(db), casPolicy())

	bundle := casBundle(t)
	const token = "cas-upload-token"
	preview := domain.WorkOrderPreview{
		ID:              "cas-upload",
		WorkOrderID:     "order-cas-upload",
		Kind:            domain.PreviewKindStatic,
		Status:          domain.PreviewPending,
		SourcePath:      "dist",
		EntryFile:       "index.html",
		UploadTokenHash: hashToken(token),
		UploadMaxBytes:  1 << 20,
		UploadExpiresAt: time.Now().Add(time.Hour),
		CreatedAt:       time.Now().UTC(),
		UpdatedAt:       time.Now().UTC(),
	}
	if err := db.PutPreview(preview); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	outcomes := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			outcomes <- svc.AcceptUpload(context.Background(), preview.ID, token, bytes.NewReader(bundle))
		}()
	}
	wg.Wait()
	close(outcomes)

	accepted, refused := 0, 0
	for err := range outcomes {
		switch {
		case err == nil:
			accepted++
		case strings.Contains(err.Error(), "not accepting uploads"),
			// The upload token is one-time: the winner clears it when it
			// stores the bundle, so the loser may read a rotated token
			// instead of a claimed preview. Both are the same refusal.
			strings.Contains(err.Error(), "upload token mismatch"):
			refused++
		default:
			t.Fatalf("unexpected upload error: %v", err)
		}
	}
	if accepted != 1 || refused != 1 {
		t.Fatalf("accepted=%d refused=%d, want exactly one of each", accepted, refused)
	}

	got, ok := db.Preview(preview.ID)
	if !ok || got.Status != domain.PreviewReady {
		t.Fatalf("upload did not settle as ready: %+v", got)
	}
	if got.StorageKey == "" || got.FileCount != 1 {
		t.Fatalf("stored bundle was not recorded: %+v", got)
	}
}

// A bundle that is too large is refused, and the preview stays open so that
// the agent can try again.
func TestOversizedUploadIsRefused(t *testing.T) {
	db, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	svc := NewService(db, NewDBStore(db), casPolicy())

	const token = "cas-limit-token"
	preview := domain.WorkOrderPreview{
		ID:              "cas-limit",
		WorkOrderID:     "order-cas-limit",
		Kind:            domain.PreviewKindStatic,
		Status:          domain.PreviewPending,
		EntryFile:       "index.html",
		UploadTokenHash: hashToken(token),
		UploadMaxBytes:  4,
		UploadExpiresAt: time.Now().Add(time.Hour),
		CreatedAt:       time.Now().UTC(),
		UpdatedAt:       time.Now().UTC(),
	}
	if err := db.PutPreview(preview); err != nil {
		t.Fatal(err)
	}
	err = svc.AcceptUpload(context.Background(), preview.ID, token, strings.NewReader("far too large"))
	if !errors.Is(err, ErrLimitExceeded) {
		t.Fatalf("oversized upload = %v, want ErrLimitExceeded", err)
	}
}

// The upload token has to match the hash that was stored with the preview.
func TestUploadRejectsWrongToken(t *testing.T) {
	db, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	svc := NewService(db, NewDBStore(db), casPolicy())

	const token = "cas-right-token"
	preview := domain.WorkOrderPreview{
		ID:              "cas-token",
		WorkOrderID:     "order-cas-token",
		Kind:            domain.PreviewKindStatic,
		Status:          domain.PreviewPending,
		EntryFile:       "index.html",
		UploadTokenHash: hashToken(token),
		UploadMaxBytes:  1 << 20,
		UploadExpiresAt: time.Now().Add(time.Hour),
		CreatedAt:       time.Now().UTC(),
		UpdatedAt:       time.Now().UTC(),
	}
	if err := db.PutPreview(preview); err != nil {
		t.Fatal(err)
	}
	if err := svc.AcceptUpload(context.Background(), preview.ID, "cas-wrong-token", bytes.NewReader(casBundle(t))); err == nil {
		t.Fatal("upload with a wrong token was accepted")
	}
}
