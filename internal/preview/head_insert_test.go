package preview

import (
	"strings"
	"testing"
)

// The tags the gateway adds to a preview page carry a marker of their own,
// so a page that already has one is left alone.
const (
	viewportMarker = "data-looplite-preview-viewport"
	backendMarker  = "data-looplite-preview-backend"
	historyMarker  = "data-looplite-preview-history"
)

// The tag goes right behind the opening <head> tag, whatever its spelling
// and attributes are.
func TestTagLandsBehindTheHeadTag(t *testing.T) {
	cases := []struct {
		label string
		doc   string
		want  string
		found bool
	}{
		{label: "plain head", doc: `<html><head></head></html>`, want: `<html><head>T</head></html>`, found: true},
		{label: "upper case head", doc: `<HTML><HEAD></HEAD></HTML>`, want: `<HTML><HEAD>T</HEAD></HTML>`, found: true},
		{label: "head with attributes", doc: `<head lang="en"><title>x</title></head>`, want: `<head lang="en">T<title>x</title></head>`, found: true},
		{label: "the bare head wins", doc: `<head lang="en"></head><head>`, want: `<head lang="en"></head><head>T`, found: true},
		{label: "no head at all", doc: `<body>x</body>`, want: `<body>x</body>`, found: false},
		{label: "head that is never closed", doc: `<head lang="en"`, want: `<head lang="en"`, found: false},
		{label: "a header element is not a head", doc: `<header>x</header>`, want: `<header>x</header>`, found: false},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			got, found := insertAfterHeadOpen(tc.doc, "T")
			if found != tc.found || got != tc.want {
				t.Fatalf("got (%q, %v), want (%q, %v)", got, found, tc.want, tc.found)
			}
		})
	}
}

// The tag goes right in front of the closing </head> tag.
func TestTagLandsBeforeTheHeadTag(t *testing.T) {
	cases := []struct {
		label string
		doc   string
		want  string
		found bool
	}{
		{label: "plain head", doc: `<head><title>x</title></head><body>`, want: `<head><title>x</title>T</head><body>`, found: true},
		{label: "upper case head", doc: `<HEAD></HEAD>`, want: `<HEAD>T</HEAD>`, found: true},
		{label: "head that is never closed", doc: `<head><body>`, want: `<head><body>`, found: false},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			got, found := insertBeforeHeadClose(tc.doc, "T")
			if found != tc.found || got != tc.want {
				t.Fatalf("got (%q, %v), want (%q, %v)", got, found, tc.want, tc.found)
			}
		})
	}
}

// Every injector has to keep its place in the document: the base tag and the
// backend script belong at the start of the head, the viewport style and the
// history shim at its end.
func TestInjectorsKeepTheirPlace(t *testing.T) {
	const prefix = "/preview/x"
	const base = `<base href="/preview/x/">`

	documents := map[string]string{
		`<head></head>`:           `<head>` + base + `</head>`,
		`<HEAD class="a"></HEAD>`: `<HEAD class="a">` + base + `</HEAD>`,
		`<head`:                   base + `<head`,
		`<p>x</p>`:                base + `<p>x</p>`,
	}
	for doc, want := range documents {
		if got := injectBaseTag(doc, prefix); got != want {
			t.Errorf("injectBaseTag(%q) = %q, want %q", doc, got, want)
		}
	}

	viewport := injectPreviewViewport(`<head><title>t</title></head>`)
	if !strings.HasPrefix(viewport, `<head><title>t</title><style `+viewportMarker+`>`) {
		t.Errorf("the viewport style was not placed before </head>: %q", viewport)
	}
	if !strings.HasSuffix(viewport, `</style></head>`) {
		t.Errorf("the viewport style is not closed inside the head: %q", viewport)
	}

	backend := injectPreviewBackend(`<html><head lang="en"><title>t</title></head></html>`, prefix, "https://api.example")
	if !strings.HasPrefix(backend, `<html><head lang="en"><script `+backendMarker+`>`) {
		t.Errorf("the backend script was not placed after <head ...>: %q", backend)
	}
	if !strings.HasSuffix(backend, `</script><title>t</title></head></html>`) {
		t.Errorf("the backend script is not closed inside the head: %q", backend)
	}
	if got := injectPreviewBackend(`<head`, prefix, "https://api.example"); !strings.HasPrefix(got, `<script `+backendMarker+`>`) {
		t.Errorf("the backend script has no fallback: %q", got)
	}

	history := injectPreviewHistory(`<head><title>t</title></head>`, prefix, false)
	if !strings.HasPrefix(history, `<head><title>t</title><script `+historyMarker+`>`) {
		t.Errorf("the history shim was not placed before </head>: %q", history)
	}
	if !strings.HasSuffix(history, `</script></head>`) {
		t.Errorf("the history shim is not closed inside the head: %q", history)
	}
}

// A page that already carries a marker is not touched a second time.
func TestInjectorsDoNotRunTwice(t *testing.T) {
	const prefix = "/preview/x"
	docs := map[string]func(string) string{
		`<html ` + viewportMarker + `></html>`: func(doc string) string { return injectPreviewViewport(doc) },
		`<html ` + backendMarker + `></html>`:  func(doc string) string { return injectPreviewBackend(doc, prefix, "https://api.example") },
		`<html ` + historyMarker + `></html>`:  func(doc string) string { return injectPreviewHistory(doc, prefix, false) },
	}
	for doc, inject := range docs {
		got := inject(doc)
		if strings.Count(got, doc) != 1 {
			t.Errorf("the marker of %q was not kept exactly once: %q", doc, got)
		}
	}
}
