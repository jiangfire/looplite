package preview

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The policy comes from the environment. A value that is out of range falls
// back to the default, and the public URL decides the origin the preview is
// served from.
func TestPolicyIsReadFromTheEnvironment(t *testing.T) {
	t.Setenv("LOOPLITE_PREVIEW_PUBLIC_URL", "http://preview.example/path?q=1")
	t.Setenv("LOOPLITE_PREVIEW_MAX_FILES", "50001")
	t.Setenv("LOOPLITE_PREVIEW_MAX_COMPRESSED", "bad")
	t.Setenv("LOOPLITE_PREVIEW_MAX_EXPANDED", "1")
	t.Setenv("LOOPLITE_PREVIEW_TTL", "15m")
	t.Setenv("LOOPLITE_PREVIEW_SESSION_TTL", "-1")

	cfg := LoadConfig()
	if cfg.PublicScheme != "http" || cfg.PublicHost != "preview.example" {
		t.Fatalf("public origin = %s://%s", cfg.PublicScheme, cfg.PublicHost)
	}
	if cfg.MaxFiles != DefaultMaxFiles || cfg.MaxCompressed != DefaultMaxCompressed {
		t.Fatalf("limits = %#v", cfg)
	}
	if cfg.DefaultRetention != 15*time.Minute || cfg.SessionTTL != DefaultSessionTTL {
		t.Fatalf("durations = %#v", cfg)
	}
}

// A serving origin without a scheme is read as https. Everything that is
// not a plain http(s) origin is refused.
func TestServingOriginIsParsed(t *testing.T) {
	for _, raw := range []string{"", "ftp://host", "https://u:p@host", "://bad"} {
		if _, _, ok := SplitPublicURL(raw); ok {
			t.Fatalf("origin %q was accepted", raw)
		}
	}
	scheme, host, ok := SplitPublicURL("example.com")
	if !ok || scheme != "https" || host != "example.com" {
		t.Fatalf("origin without a scheme = %q %q %v", scheme, host, ok)
	}
}

// The rewritten page carries the base tag, the referrer policy and the two
// scripts, and every root relative reference points into the preview.
func TestRewrittenPageCarriesThePreviewWiring(t *testing.T) {
	const prefix = "/preview/token"
	page := `<html><head data-x="1"><meta name=referrer content=no-referrer></head><body>` +
		`<img src="/assets/a.png"><a href="/route">x</a><style>.a{background:url( '/img/a.png')}</style></body></html>`
	out := string(rewritePreviewHTML([]byte(page), prefix, "https://api.example/path", false))
	for _, want := range []string{
		`<base href="/preview/token/">`,
		`content="same-origin"`,
		backendMarker,
		historyMarker,
		`/preview/token/assets/a.png`,
		`/preview/token/img/a.png`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the rewritten page is missing %q: %s", want, out)
		}
	}
}

// A page that brings its own base tag keeps it.
func TestExistingBaseTagIsKept(t *testing.T) {
	if got := injectBaseTag(`<base href="/">x`, "/preview/token"); got != `<base href="/">x` {
		t.Fatalf("the base tag changed: %s", got)
	}
	if got := injectBaseTag("plain", ""); !strings.HasPrefix(got, `<base href="/">`) {
		t.Fatalf("the base tag has no fallback: %s", got)
	}
}

// A document that is too large to rewrite is handed out unchanged.
func TestOversizedDocumentIsNotRewritten(t *testing.T) {
	large := make([]byte, maxRewrittenHTML+1)
	if got := rewritePreviewHTML(large, "/preview/token", "", false); len(got) != len(large) {
		t.Fatal("an oversized document was rewritten")
	}
}

// Stylesheets and scripts address their assets from the root, so the paths
// have to move under the preview. A protocol relative or an already prefixed
// address stays as it is.
func TestAssetAddressesMoveUnderThePreview(t *testing.T) {
	const prefix = "/preview/token"
	css := rewriteCSSURLs(`url(//cdn/a) url("/already/a") url(/x)`, prefix)
	if !strings.Contains(css, `url(/preview/token/x)`) || strings.Contains(css, `/preview/token//cdn`) {
		t.Fatalf("css = %s", css)
	}
	script := rewriteJSRootURLs(`"/assets/a" '/api/x'`, prefix)
	if !strings.Contains(script, `"/preview/token/assets/a"`) || strings.Contains(script, `/preview/token/api`) {
		t.Fatalf("js = %s", script)
	}
}

// The response headers keep the page away from the rest of the platform:
// no sniffing, no embedding outside the configured ancestors and a strict
// content security policy.
func TestPreviewResponseHeadersAreLockedDown(t *testing.T) {
	svc := &Service{cfg: Config{PublicHost: "public.example", FrameAncestors: "https://parent.example"}}
	rr := httptest.NewRecorder()
	svc.writePreviewHeaders(rr, "app.abc.js", "https://api.example/a")
	header := rr.Header()
	if !strings.Contains(header.Get("Content-Security-Policy"), "https://api.example") {
		t.Fatalf("the policy does not name the backend: %q", header.Get("Content-Security-Policy"))
	}
	if !strings.Contains(header.Get("Cache-Control"), "immutable") {
		t.Fatalf("a hashed asset is not cached: %q", header.Get("Cache-Control"))
	}
	if header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("sniffing is not switched off: %q", header.Get("X-Content-Type-Options"))
	}
	if header.Get("Referrer-Policy") != "same-origin" {
		t.Fatalf("referrer policy = %q", header.Get("Referrer-Policy"))
	}
}

// Only the origin of the backend ends up in the policy. A backend that is
// not an http(s) address has no origin at all.
func TestBackendOriginIsOnlyAnHttpOrigin(t *testing.T) {
	if got := backendOrigin("file:///tmp/x"); got != "" {
		t.Fatalf("backend origin = %q", got)
	}
	if got := backendOrigin("https://api.example/v1"); got != "https://api.example" {
		t.Fatalf("backend origin = %q", got)
	}
}

// A navigation that leaves the preview path is pulled back under it, but only
// when the browser says the request comes from the page itself.
func TestNavigationAwayFromThePreviewIsCaught(t *testing.T) {
	svc := &Service{cfg: Config{PublicHost: "public.example"}}
	token := strings.Repeat("a", tokenHexLen)
	page := "https://public.example/preview/" + token + "/index.html"

	cases := []struct {
		label  string
		method string
		target string
		accept string
		mode   string
		site   string
		want   bool
	}{
		{label: "fetch metadata", method: http.MethodGet, target: "https://public.example/login?q=1", accept: "text/html", mode: "navigate", site: "same-origin", want: true},
		{label: "a request that is not a navigation", method: http.MethodGet, target: "https://public.example/login", accept: "text/html", mode: "cors", site: "same-origin", want: false},
		{label: "a post is not a navigation", method: http.MethodPost, target: "http://public.example/login", accept: "text/html", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.target, nil)
			req.Header.Set("Accept", tc.accept)
			if tc.mode != "" {
				req.Header.Set("Sec-Fetch-Mode", tc.mode)
			}
			if tc.site != "" {
				req.Header.Set("Sec-Fetch-Site", tc.site)
			}
			req.Header.Set("Referer", page)
			if _, ok := svc.StrayNavigationTarget(req); ok != tc.want {
				t.Fatalf("StrayNavigationTarget = %v, want %v", ok, tc.want)
			}
		})
	}
}
