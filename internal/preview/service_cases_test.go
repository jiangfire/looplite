package preview

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"looplite/internal/domain"
	"looplite/internal/repo"
	"looplite/internal/testutil"
)

// serviceCaseService builds a preview service on a throwaway database.
func serviceCaseService(t *testing.T) (*Service, *repo.Store) {
	t.Helper()
	db, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	svc := NewService(db, nil, Config{
		PublicScheme: "https", PublicHost: "preview.example",
		MaxFiles: 20, MaxCompressed: 1 << 20, MaxExpanded: 1 << 20,
		DefaultRetention: time.Hour, UploadTimeout: time.Minute, SessionTTL: time.Minute,
	})
	return svc, db
}

// The policy is read from the environment, and every value that is out of
// range falls back to the default.
func TestPolicyAndEnvironmentHelpers(t *testing.T) {
	for _, tc := range []struct {
		raw    string
		scheme string
		host   string
		ok     bool
	}{
		{raw: "preview.example.com/path?q=1", scheme: "https", host: "preview.example.com", ok: true},
		{raw: "http://localhost:8080/x", scheme: "http", host: "localhost:8080", ok: true},
		{raw: "", scheme: "", host: "", ok: false},
		{raw: "ftp://example.com", scheme: "", host: "", ok: false},
		{raw: "https://user@example.com", scheme: "", host: "", ok: false},
		{raw: "://bad", scheme: "", host: "", ok: false},
	} {
		scheme, host, ok := SplitPublicURL(tc.raw)
		if scheme != tc.scheme || host != tc.host || ok != tc.ok {
			t.Fatalf("SplitPublicURL(%q) = %q %q %v", tc.raw, scheme, host, ok)
		}
	}

	t.Setenv("LOOPLITE_PREVIEW_PUBLIC_URL", "http://preview.example.test/base")
	t.Setenv("LOOPLITE_PREVIEW_MAX_FILES", "123")
	t.Setenv("LOOPLITE_PREVIEW_MAX_COMPRESSED", "456")
	t.Setenv("LOOPLITE_PREVIEW_MAX_EXPANDED", "789")
	t.Setenv("LOOPLITE_PREVIEW_TTL", "2h")
	t.Setenv("LOOPLITE_PREVIEW_SESSION_TTL", "bad")
	cfg := LoadConfig()
	if cfg.PublicScheme != "http" || cfg.PublicHost != "preview.example.test" ||
		cfg.MaxFiles != 123 || cfg.MaxCompressed != 456 || cfg.MaxExpanded != 789 ||
		cfg.DefaultRetention != 2*time.Hour || cfg.SessionTTL != DefaultSessionTTL {
		t.Fatalf("config = %#v", cfg)
	}

	for _, key := range []string{
		"LOOPLITE_PREVIEW_MAX_FILES",
		"LOOPLITE_PREVIEW_MAX_COMPRESSED",
		"LOOPLITE_PREVIEW_MAX_EXPANDED",
		"LOOPLITE_PREVIEW_TTL",
	} {
		t.Setenv(key, "-1")
	}
	cfg = LoadConfig()
	if cfg.MaxFiles != DefaultMaxFiles || cfg.MaxCompressed != DefaultMaxCompressed ||
		cfg.MaxExpanded != DefaultMaxExpanded || cfg.DefaultRetention != DefaultRetention {
		t.Fatalf("invalid values were not defaulted: %#v", cfg)
	}

	t.Setenv("LOOPLITE_PREVIEW_MAX_FILES", "999999")
	t.Setenv("LOOPLITE_PREVIEW_MAX_COMPRESSED", "9999999999")
	t.Setenv("LOOPLITE_PREVIEW_MAX_EXPANDED", "9999999999")
	t.Setenv("LOOPLITE_PREVIEW_TTL", "1000h")
	cfg = LoadConfig()
	if cfg.MaxFiles != DefaultMaxFiles || cfg.MaxCompressed != DefaultMaxCompressed ||
		cfg.MaxExpanded != DefaultMaxExpanded || cfg.DefaultRetention != DefaultRetention {
		t.Fatalf("oversized values were not clamped: %#v", cfg)
	}

	t.Setenv("SVC_CASE_INT", "")
	if intFromEnv("SVC_CASE_INT", 7) != 7 || int64FromEnv("SVC_CASE_INT", 8) != 8 || durationFromEnv("SVC_CASE_INT", time.Second) != time.Second {
		t.Fatal("the helpers did not fall back on an empty value")
	}
	t.Setenv("SVC_CASE_INT", "nonsense")
	if intFromEnv("SVC_CASE_INT", 7) != 7 || int64FromEnv("SVC_CASE_INT", 8) != 8 {
		t.Fatal("the helpers did not fall back on a malformed value")
	}
	if validSessionToken(strings.Repeat("g", 32)) || validSessionToken(strings.Repeat("a", 31)) {
		t.Fatal("a malformed access token was accepted")
	}
	for _, member := range []string{"", "/absolute", "../escape", "."} {
		if _, err := SanitizeArchiveMember(member); err == nil {
			t.Fatalf("the archive member %q was accepted", member)
		}
	}
}

// A navigation that leaves the preview path is pulled back under it, but
// only when the browser says the request comes from the page itself.
func TestNavigationAwayFromThePreview(t *testing.T) {
	svc, _ := serviceCaseService(t)
	token := strings.Repeat("a", 32)
	cases := []struct {
		name, method, accept, mode, site, referer, host string
		ok                                              bool
	}{
		{"navigate", "GET", "text/html", "navigate", "same-origin", "https://preview.example/preview/" + token + "/page", "preview.example", true},
		{"head fallback", "HEAD", "text/html", "", "", "https://preview.example/preview/" + token + "/", "preview.example", true},
		{"not navigation", "POST", "text/html", "", "", "https://preview.example/preview/" + token + "/", "preview.example", false},
		{"bad referrer", "GET", "text/html", "", "", ":", "preview.example", false},
		{"cross site", "GET", "text/html", "navigate", "cross-site", "https://preview.example/preview/" + token + "/", "preview.example", false},
		{"wrong host", "GET", "text/html", "", "", "https://other.example/preview/" + token + "/", "another.example", false},
		{"wrong path", "GET", "text/html", "", "", "https://preview.example/other", "preview.example", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "https://"+tc.host+"/login?q=1", nil)
			req.Header.Set("Accept", tc.accept)
			req.Header.Set("Sec-Fetch-Mode", tc.mode)
			req.Header.Set("Sec-Fetch-Site", tc.site)
			req.Header.Set("Referer", tc.referer)
			target, ok := svc.StrayNavigationTarget(req)
			if ok != tc.ok || (ok && !strings.Contains(target, "/login?q=1")) {
				t.Fatalf("%s = %q %v", tc.name, target, ok)
			}
		})
	}
}

// Every injector puts its tag into the head and leaves a page that already
// carries the tag alone.
func TestPageInjectors(t *testing.T) {
	if got := injectPreviewViewport(`<html ` + viewportMarker + `></html>`); !strings.Contains(got, viewportMarker) {
		t.Fatal("the existing viewport marker was lost")
	}
	if got := injectPreviewViewport(`<body>x</body>`); !strings.HasPrefix(got, `<style`) {
		t.Fatal("the viewport style has no fallback")
	}
	if got := injectPreviewBackend(`<html><head lang="en"></head></html>`, "/preview/x", "https://api.example"); !strings.Contains(got, backendMarker) {
		t.Fatal("the backend script was not injected into an attributed head")
	}
	if got := injectPreviewBackend(`<body>x</body>`, "/preview/x", "https://api.example"); !strings.HasPrefix(got, `<script`) {
		t.Fatal("the backend script has no fallback")
	}
	if got := injectPreviewHistory(`<body>x</body>`, "/preview/x", false); !strings.HasPrefix(got, `<script`) {
		t.Fatal("the history shim has no fallback")
	}
	if got := injectPreviewHistory(`<html `+historyMarker+`></html>`, "/preview/x", false); !strings.Contains(got, historyMarker) {
		t.Fatal("the existing history marker was lost")
	}
	if got := rewriteRootRelativeRefs("unchanged", ""); got != "unchanged" {
		t.Fatal("an empty prefix rewrote the references")
	}
}

// The archive refuses every source that could reach outside the bundle or
// that breaks one of the limits.
func TestArchiveRefusesUnsafeSources(t *testing.T) {
	workspace := t.TempDir()
	dist := filepath.Join(workspace, "dist")
	if err := os.MkdirAll(dist, 0o755); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(dist, "index.html")
	if err := os.WriteFile(index, []byte("0123456789"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "app.js"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	limits := Limits{MaxFiles: 10, MaxCompressed: 1 << 20, MaxExpanded: 1 << 20}
	for _, tc := range []struct {
		name, source, entry string
		limits              Limits
	}{
		{"source outside the workspace", "../dist", "index.html", limits},
		{"entry outside the workspace", "dist", "../index.html", limits},
		{"missing source", "missing", "index.html", limits},
		{"source is a file", "dist/index.html", "index.html", limits},
		{"missing entry", "dist", "missing.html", limits},
		{"too many files", "dist", "index.html", Limits{MaxFiles: 1, MaxCompressed: 1 << 20, MaxExpanded: 1 << 20}},
		{"expanded size", "dist", "index.html", Limits{MaxFiles: 10, MaxCompressed: 1 << 20, MaxExpanded: 1}},
		{"compressed size", "dist", "index.html", Limits{MaxFiles: 10, MaxCompressed: 1, MaxExpanded: 1 << 20}},
	} {
		if _, err := ArchiveDir(workspace, tc.source, tc.entry, tc.limits, &bytes.Buffer{}); err == nil {
			t.Fatalf("the archive accepted %s", tc.name)
		}
	}
	counter := &countWriter{w: &bytes.Buffer{}, limit: 2}
	if _, err := counter.Write([]byte("abc")); !errors.Is(err, ErrLimitExceeded) {
		t.Fatalf("counter = %v", err)
	}
}

// A symlink inside the bundle could point anywhere, so the archive refuses
// it instead of following it.
func TestArchiveRefusesSymlinks(t *testing.T) {
	testutil.RequireSymlink(t)
	workspace := t.TempDir()
	dist := filepath.Join(workspace, "dist")
	if err := os.MkdirAll(dist, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("index.html", filepath.Join(dist, "link")); err != nil {
		t.Fatal(err)
	}
	limits := Limits{MaxFiles: 10, MaxCompressed: 1 << 20, MaxExpanded: 1 << 20}
	if _, err := ArchiveDir(workspace, "dist", "index.html", limits, &bytes.Buffer{}); !errors.Is(err, ErrUnsupportedEntry) {
		t.Fatalf("symlink = %v", err)
	}
}

// A hard link inside the bundle would give the same bytes two names, so it
// is refused like a symlink. Windows cannot tell a hard link from a plain
// file, so the check is skipped there.
func TestArchiveRefusesHardLinks(t *testing.T) {
	workspace := t.TempDir()
	dist := filepath.Join(workspace, "dist")
	if err := os.MkdirAll(dist, 0o755); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(dist, "index.html")
	if err := os.WriteFile(index, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	hard := filepath.Join(dist, "hard")
	if err := os.Link(index, hard); err != nil {
		t.Skipf("hard links are not available here: %v", err)
	}
	info, err := os.Lstat(hard)
	if err != nil {
		t.Fatal(err)
	}
	if !fileIsHardLinked(info) {
		t.Skip("this platform cannot detect hard links")
	}
	limits := Limits{MaxFiles: 10, MaxCompressed: 1 << 20, MaxExpanded: 1 << 20}
	if _, err := ArchiveDir(workspace, "dist", "index.html", limits, &bytes.Buffer{}); !errors.Is(err, ErrUnsupportedEntry) {
		t.Fatalf("hard link = %v", err)
	}
}

// The archive reader accepts a well formed bundle and refuses everything
// else.
func TestTarInspectionAndExtractionMatrix(t *testing.T) {
	makeBundle := func(headers []*tar.Header, bodies [][]byte) []byte {
		var out bytes.Buffer
		zw, err := zstd.NewWriter(&out)
		if err != nil {
			t.Fatal(err)
		}
		tw := tar.NewWriter(zw)
		for i, header := range headers {
			if err := tw.WriteHeader(header); err != nil {
				t.Fatal(err)
			}
			if i < len(bodies) && bodies[i] != nil {
				if _, err := tw.Write(bodies[i]); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	limits := Limits{MaxFiles: 4, MaxCompressed: 1 << 20, MaxExpanded: 1 << 20}
	valid := makeBundle(
		[]*tar.Header{{Name: "assets/", Typeflag: tar.TypeDir, Mode: 0o755}, {Name: "index.html", Typeflag: tar.TypeReg, Mode: 0o644, Size: 2}},
		[][]byte{nil, []byte("ok")},
	)
	if result, err := InspectTarZst(bytes.NewReader(valid), "index.html", limits); err != nil || result.FileCount != 1 {
		t.Fatalf("inspect valid = %#v, %v", result, err)
	}
	dest := filepath.Join(t.TempDir(), "expanded")
	if err := ExtractTarZst(bytes.NewReader(valid), dest, limits); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(filepath.Join(dest, "index.html")); err != nil || string(body) != "ok" {
		t.Fatalf("extracted = %q, %v", body, err)
	}
	if body, err := ReadTarZstMember(bytes.NewReader(valid), "index.html", limits); err != nil || string(body) != "ok" {
		t.Fatalf("member = %q, %v", body, err)
	}
	if _, err := ReadTarZstMember(bytes.NewReader(valid), "missing", limits); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing member = %v", err)
	}
	special := makeBundle([]*tar.Header{{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "index.html"}}, nil)
	for _, call := range []func() error{
		func() error { _, err := InspectTarZst(bytes.NewReader(special), "index.html", limits); return err },
		func() error { return ExtractTarZst(bytes.NewReader(special), filepath.Join(t.TempDir(), "x"), limits) },
		func() error { _, err := ReadTarZstMember(bytes.NewReader(special), "link", limits); return err },
	} {
		if err := call(); !errors.Is(err, ErrUnsupportedEntry) {
			t.Fatalf("special archive = %v", err)
		}
	}
	if _, err := InspectTarZst(strings.NewReader("bad"), "index.html", limits); err == nil {
		t.Fatal("a malformed archive was accepted")
	}
	if _, err := InspectTarZst(bytes.NewReader(valid), "missing", limits); !errors.Is(err, ErrMissingIndex) {
		t.Fatalf("missing entry = %v", err)
	}
	oneByte := Limits{MaxFiles: 1, MaxCompressed: 1, MaxExpanded: 1}
	if _, err := InspectTarZst(bytes.NewReader(valid), "index.html", oneByte); err == nil {
		t.Fatal("a bundle that breaks the limits was accepted")
	}
	if err := ExtractTarZst(bytes.NewReader(valid), filepath.Join(t.TempDir(), "limited"), oneByte); !errors.Is(err, ErrLimitExceeded) {
		t.Fatalf("limited extract = %v", err)
	}
	if _, err := ReadTarZstMember(bytes.NewReader(valid), "index.html", oneByte); !errors.Is(err, ErrLimitExceeded) {
		t.Fatalf("limited member = %v", err)
	}
	if err := ExtractTarZst(strings.NewReader("bad"), filepath.Join(t.TempDir(), "bad"), limits); err == nil {
		t.Fatal("a malformed archive was extracted")
	}
	if _, err := ReadTarZstMember(strings.NewReader("bad"), "index.html", limits); err == nil {
		t.Fatal("a malformed archive was read")
	}
	if err := writeDownloadZIP(context.Background(), bytes.NewReader(valid), "missing.html", limits, &bytes.Buffer{}); !errors.Is(err, ErrMissingIndex) {
		t.Fatalf("download without the entry = %v", err)
	}
	if err := writeDownloadZIP(context.Background(), bytes.NewReader(special), "link", limits, &bytes.Buffer{}); !errors.Is(err, ErrUnsupportedEntry) {
		t.Fatalf("download of a special entry = %v", err)
	}
	duplicate := makeBundle(
		[]*tar.Header{{Name: "index.html", Typeflag: tar.TypeReg, Size: 1}, {Name: "index.html", Typeflag: tar.TypeReg, Size: 1}},
		[][]byte{[]byte("a"), []byte("b")},
	)
	if err := writeDownloadZIP(context.Background(), bytes.NewReader(duplicate), "index.html", limits, &bytes.Buffer{}); err == nil {
		t.Fatal("a duplicated member was downloaded")
	}
	if err := writeDownloadZIP(context.Background(), bytes.NewReader(valid), "index.html", Limits{MaxFiles: 1, MaxExpanded: 1}, &bytes.Buffer{}); !errors.Is(err, ErrLimitExceeded) {
		t.Fatalf("limited download = %v", err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := writeDownloadZIP(canceled, bytes.NewReader(valid), "index.html", limits, &bytes.Buffer{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled download = %v", err)
	}
}

// The blob store checks the length, the digest and the context before it
// writes anything.
func TestBlobStoreChecksItsInput(t *testing.T) {
	_, db := serviceCaseService(t)
	store := NewDBStore(db)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := store.Put(ctx, "x", strings.NewReader("x"), 1, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled put = %v", err)
	}
	if err := store.Put(context.Background(), "x", strings.NewReader("x"), 2, ""); err == nil {
		t.Fatal("a bundle of the wrong length was accepted")
	}
	if err := store.Put(context.Background(), "x", brokenReader{}, 0, ""); err == nil {
		t.Fatal("a failing reader was accepted")
	}
	if _, err := containsAny(brokenReader{}, [][]byte{[]byte("needle")}); err == nil {
		t.Fatal("a failing reader was scanned")
	}
	if err := store.Put(context.Background(), "x", strings.NewReader("x"), 1, strings.Repeat("0", 64)); err == nil {
		t.Fatal("a bundle of the wrong digest was accepted")
	}
	if err := store.Put(context.Background(), "", strings.NewReader("blob"), 0, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Open(context.Background(), "missing"); !errors.Is(err, ErrPreviewNotFound) {
		t.Fatalf("missing blob = %v", err)
	}
	if _, _, err := store.Open(ctx, "missing"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled open = %v", err)
	}
	if err := store.Delete(ctx, "missing"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled delete = %v", err)
	}
	if err := store.Delete(context.Background(), "missing"); err != nil {
		t.Fatalf("delete of a missing blob = %v", err)
	}
}

// brokenReader always fails.
type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, errors.New("read failure") }

// The upload token is issued with the preview and replaced when a new upload
// starts. An upload that is already running keeps its token.
func TestUploadTokenIsIssuedAndReplaced(t *testing.T) {
	svc, db := serviceCaseService(t)
	order := domain.WorkOrder{ID: "order-token", ProjectID: "project-token"}
	contract := &domain.PreviewContract{Enabled: true, Kind: "static", SourcePath: "dist", IndexFile: "index.html"}

	preview, token, err := svc.BeginUpload(order, contract)
	if err != nil || token == "" {
		t.Fatalf("BeginUpload = %v, %q", err, token)
	}
	if preview.Status != domain.PreviewPending || preview.WorkOrderID != order.ID {
		t.Fatalf("preview = %+v", preview)
	}

	_, second, err := svc.BeginUpload(order, contract)
	if err != nil {
		t.Fatal(err)
	}
	if second == "" || second == token {
		t.Fatalf("the second upload reused the first token %q", token)
	}
	stored, ok := db.Preview(preview.ID)
	if !ok || stored.UploadTokenHash != hashToken(second) {
		t.Fatalf("the stored token does not match the newest one: %+v", stored)
	}

	archiving := stored
	archiving.Status = domain.PreviewArchiving
	if err := db.PutPreview(archiving); err != nil {
		t.Fatal(err)
	}
	busy, busyToken, err := svc.BeginUpload(order, contract)
	if err != nil {
		t.Fatal(err)
	}
	if busyToken != "" {
		t.Fatalf("a running upload handed out a second token %q", busyToken)
	}
	if busy.Status != domain.PreviewArchiving {
		t.Fatalf("a running upload was reset: %+v", busy)
	}
}

// A preview that is ready stays ready: a failure or a skip must not take it
// away from the reviewer.
func TestReadyPreviewSurvivesFailureAndSkip(t *testing.T) {
	svc, db := serviceCaseService(t)
	order := domain.WorkOrder{ID: "order-ready", ProjectID: "project-ready"}
	preview := domain.WorkOrderPreview{
		ID:          domain.PreviewID(order.ID),
		WorkOrderID: order.ID,
		Kind:        domain.PreviewKindStatic,
		Status:      domain.PreviewReady,
		StorageKey:  "key",
		EntryFile:   "index.html",
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}
	if err := db.PutPreview(preview); err != nil {
		t.Fatal(err)
	}
	svc.Fail(preview, errors.New("stale archiver"))
	svc.Skip(order, "must not replace a ready preview")

	got, ok := db.Preview(preview.ID)
	if !ok || got.Status != domain.PreviewReady {
		t.Fatalf("the ready preview changed: %+v", got)
	}
}

// A failure of an open preview is recorded, and the message is cut to the
// length the row can hold.
func TestFailureIsRecordedAndClipped(t *testing.T) {
	svc, db := serviceCaseService(t)
	preview := domain.WorkOrderPreview{
		ID:          "preview-failed",
		WorkOrderID: "order-failed",
		Kind:        domain.PreviewKindStatic,
		Status:      domain.PreviewPending,
		EntryFile:   "index.html",
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}
	if err := db.PutPreview(preview); err != nil {
		t.Fatal(err)
	}
	svc.Fail(preview, errors.New(strings.Repeat("x", 900)))
	got, ok := db.Preview(preview.ID)
	if !ok || got.Status != domain.PreviewFailed || len(got.ErrorText) != 800 {
		t.Fatalf("failed preview = %+v", got)
	}
	// A second failure does not change a preview that is no longer open.
	svc.Fail(got, errors.New("later"))
	again, _ := db.Preview(preview.ID)
	if again.Status != domain.PreviewFailed || again.ErrorText != got.ErrorText {
		t.Fatalf("the failure was recorded twice: %+v", again)
	}
}

// A preview that is skipped keeps the reason it was skipped for.
func TestSkippedPreviewKeepsItsReason(t *testing.T) {
	svc, db := serviceCaseService(t)
	order := domain.WorkOrder{ID: "order-skip", ProjectID: "project-skip"}
	svc.Skip(order, "")
	got, ok := db.Preview(domain.PreviewID(order.ID))
	if !ok || got.Status != domain.PreviewSkipped {
		t.Fatalf("skipped preview = %+v", got)
	}
	if got.ErrorText == "" {
		t.Fatal("the reason of the skip was not recorded")
	}
}

// An access grant opens the preview at its own address and can be revoked.
func TestSessionsAndDelete(t *testing.T) {
	svc, db := serviceCaseService(t)
	preview := domain.WorkOrderPreview{
		ID:          "preview-session",
		WorkOrderID: "order-session",
		Kind:        domain.PreviewKindStatic,
		Status:      domain.PreviewReady,
		StorageKey:  "blob",
		BackendURL:  "https://api.example/default",
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}
	if err := db.PutPreview(preview); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "http://internal/x", nil)
	if _, _, err := svc.CreateSession(domain.WorkOrderPreview{Status: domain.PreviewPending}, req, ""); err == nil {
		t.Fatal("a session for a preview that is not ready was created")
	}
	if _, _, err := svc.CreateSession(preview, req, "://bad"); err == nil {
		t.Fatal("a session with a broken backend was created")
	}
	req.Header.Set("X-Forwarded-Proto", "https, http")
	session, publicURL, err := svc.CreateSession(preview, req, "")
	if err != nil || !strings.HasPrefix(publicURL, "https://preview.example/preview/") {
		t.Fatalf("session = %#v, %q, %v", session, publicURL, err)
	}
	token := strings.TrimSuffix(strings.TrimPrefix(publicURL, "https://preview.example/preview/"), "/")
	if _, got, ok := svc.LookupSession(token); !ok || got.ID != preview.ID {
		t.Fatalf("lookup = %+v, %v", got, ok)
	}
	svc.RenewSession(session)

	if _, err := svc.SetPreviewBackend(preview.ID, "https://other.example/path#frag"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetPreviewBackend(preview.ID, ""); err != nil {
		t.Fatalf("clearing the backend failed: %v", err)
	}
	if _, err := svc.SetPreviewBackend("missing", ""); !errors.Is(err, ErrPreviewNotFound) {
		t.Fatalf("a missing preview = %v", err)
	}
	if _, err := svc.SetPreviewBackend(preview.ID, "ftp://bad.example"); err == nil {
		t.Fatal("an invalid backend was accepted")
	}
	if _, _, ok := svc.LookupSession("not-a-token"); ok {
		t.Fatal("a made up token was accepted")
	}

	expired, expiredURL, err := svc.CreateSession(preview, req, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DB.Model(&domain.PreviewSession{}).Where("id = ?", expired.ID).
		Update("expires_at", time.Now().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	expiredToken := strings.TrimSuffix(strings.TrimPrefix(expiredURL, "https://preview.example/preview/"), "/")
	if _, _, ok := svc.LookupSession(expiredToken); ok {
		t.Fatal("an expired session was still live")
	}

	expiredPreview := preview
	expiredPreview.ExpiresAt = time.Now().Add(-time.Minute)
	if _, err := svc.OpenDownload(context.Background(), expiredPreview); !errors.Is(err, ErrPreviewExpired) {
		t.Fatalf("download of an expired preview = %v", err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.OpenDownload(canceled, preview); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled download = %v", err)
	}

	if err := svc.RevokeSession(session.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := svc.LookupSession(token); ok {
		t.Fatal("a revoked session was still live")
	}

	if err := svc.DeleteForWorkOrder(preview.WorkOrderID); err != nil {
		t.Fatal(err)
	}
	if _, ok := db.Preview(preview.ID); ok {
		t.Fatal("the preview was not deleted")
	}
	if err := svc.DeleteForWorkOrder("missing"); err != nil {
		t.Fatalf("deleting a missing preview = %v", err)
	}
}

// A preview whose retention ran out is expired and its bundle is dropped.
func TestReconcileExpiresOldPreviews(t *testing.T) {
	svc, db := serviceCaseService(t)
	now := time.Now().UTC()
	svc.now = func() time.Time { return now }
	expired := domain.WorkOrderPreview{
		ID:          "preview-expired",
		WorkOrderID: "order-expired",
		Kind:        domain.PreviewKindStatic,
		Status:      domain.PreviewReady,
		StorageKey:  "key",
		EntryFile:   "index.html",
		ExpiresAt:   now.Add(-time.Minute),
		CreatedAt:   now.Add(-time.Hour),
		UpdatedAt:   now.Add(-time.Hour),
	}
	if err := db.PutPreview(expired); err != nil {
		t.Fatal(err)
	}
	alive := domain.WorkOrderPreview{
		ID:          "preview-alive",
		WorkOrderID: "order-alive",
		Kind:        domain.PreviewKindStatic,
		Status:      domain.PreviewReady,
		StorageKey:  "key",
		EntryFile:   "index.html",
		ExpiresAt:   now.Add(time.Hour),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := db.PutPreview(alive); err != nil {
		t.Fatal(err)
	}

	svc.Reconcile()
	got, ok := db.Preview(expired.ID)
	if !ok || got.Status != domain.PreviewExpired || got.StorageKey != "" {
		t.Fatalf("the expired preview = %+v", got)
	}
	if kept, ok := db.Preview(alive.ID); !ok || kept.Status != domain.PreviewReady {
		t.Fatalf("the live preview changed: %+v", kept)
	}
}

// The service answers for itself even when it was never built.
func TestServiceHelpers(t *testing.T) {
	var missing *Service
	if missing.Enabled() {
		t.Fatal("a service that was never built reported itself as enabled")
	}
	if missing.Config() != (Config{}) {
		t.Fatal("a service that was never built returned a policy")
	}
	svc, db := serviceCaseService(t)
	svc.now = nil
	if svc.clock().IsZero() {
		t.Fatal("the default clock returned nothing")
	}
	fallback := NewService(db, nil, Config{})
	if got := fallback.PublicURL(strings.Repeat("a", 32), nil); !strings.HasPrefix(got, "https://127.0.0.1/") {
		t.Fatalf("the fallback address = %q", got)
	}
	req := httptest.NewRequest("GET", "http://host.example/x", nil)
	req.Host = "host.example"
	if got := fallback.PublicURL("t", req); got != "http://host.example/preview/t/" {
		t.Fatalf("the address = %q", got)
	}
	plain, hash, err := newOpaqueToken()
	if err != nil || !tokenHashEqual(plain, hash) || tokenHashEqual("other", hash) {
		t.Fatal("the token helpers do not agree")
	}
}
