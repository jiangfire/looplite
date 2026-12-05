package preview

import (
	"errors"
	"fmt"
	"path"
	"strings"
	"unicode/utf8"
)

// Sentinel errors of the preview pipeline. Callers match them with
// errors.Is, so the wording behind them may change any time.
var (
	ErrUnsafePath       = errors.New("preview path is outside the run workspace")
	ErrUnsupportedEntry = errors.New("preview archive rejected a non-regular file")
	ErrMissingIndex     = errors.New("preview source is missing the entry file")
	ErrLimitExceeded    = errors.New("preview archive exceeded size or file limits")
	ErrInvalidKind      = errors.New("preview kind is not supported")
	ErrPreviewBusy      = errors.New("preview archive already in progress")
	ErrPreviewGone      = errors.New("preview is no longer archiving")
	ErrPreviewNotFound  = errors.New("preview not found")
)

const (
	// HTTPPathPrefix is the URL space the preview gateway owns.
	HTTPPathPrefix = "/preview/"
	// tokenHexLen is the length of the hex access token in a preview URL.
	tokenHexLen = 32
)

// encodedSeparators lists the percent escapes a client may use for a dot or
// a slash. A request that carries one of them is refused instead of decoded:
// the bundle index never needs an encoded path, and decoding here would let
// a client smuggle a traversal past the segment check below.
var encodedSeparators = strings.NewReplacer(
	"%2e", ".", "%2E", ".",
	"%2f", "/", "%2F", "/",
	"%5c", "/", "%5C", "/",
)

// PreviewBasePath is the URL prefix that serves one preview session.
func PreviewBasePath(token string) string {
	return strings.TrimSuffix(HTTPPathPrefix, "/") + "/" + token
}

// validSessionToken reports whether token has the shape of an access token:
// exactly tokenHexLen lowercase hex digits.
func validSessionToken(token string) bool {
	if len(token) != tokenHexLen {
		return false
	}
	for i := 0; i < len(token); i++ {
		if !isHexDigit(token[i]) {
			return false
		}
	}
	return true
}

// isHexDigit reports whether c is a lowercase hex digit.
func isHexDigit(c byte) bool {
	switch {
	case c >= '0' && c <= '9':
		return true
	case c >= 'a' && c <= 'f':
		return true
	default:
		return false
	}
}

// ParsePreviewPath splits a request path into the access token and the path
// of the wanted file inside the bundle. It reports false when the path does
// not belong to the preview gateway or when the token is malformed.
func ParsePreviewPath(raw string) (token, rel string, ok bool) {
	cleaned := path.Clean("/" + strings.TrimSpace(raw))
	rest, found := strings.CutPrefix(cleaned, strings.TrimSuffix(HTTPPathPrefix, "/")+"/")
	if !found {
		return "", "", false
	}
	token, remainder, _ := strings.Cut(rest, "/")
	if !validSessionToken(token) {
		return "", "", false
	}
	return token, remainder, true
}

// SanitizeRelPath turns a path that came from a contract into a path that is
// safe to look up inside a bundle. The result is relative, free of empty and
// dot segments and free of any encoding trick.
func SanitizeRelPath(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", fmt.Errorf("%w: empty path", ErrUnsafePath)
	}
	if strings.ContainsRune(value, 0) || !utf8.ValidString(value) {
		return "", fmt.Errorf("%w: invalid encoding", ErrUnsafePath)
	}
	if strings.Contains(value, `\`) {
		return "", fmt.Errorf("%w: backslash is not allowed", ErrUnsafePath)
	}
	if encodedSeparators.Replace(value) != value {
		return "", fmt.Errorf("%w: encoded path traversal", ErrUnsafePath)
	}
	if strings.HasPrefix(value, "/") {
		return "", fmt.Errorf("%w: absolute path", ErrUnsafePath)
	}
	for _, segment := range splitSegments(value) {
		if segment == ".." {
			return "", fmt.Errorf("%w: %s", ErrUnsafePath, raw)
		}
	}
	clean := path.Clean(value)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("%w: %s", ErrUnsafePath, raw)
	}
	for _, segment := range splitSegments(clean) {
		if segment == "." || segment == ".." {
			return "", fmt.Errorf("%w: %s", ErrUnsafePath, raw)
		}
	}
	return clean, nil
}

// SanitizeArchiveMember normalizes the name of a file inside an archive. The
// name may arrive with a leading "./" or with Windows separators; it must
// still describe a regular file below the archive root.
func SanitizeArchiveMember(name string) (string, error) {
	name = strings.TrimSpace(strings.ReplaceAll(name, `\`, "/"))
	name = strings.TrimPrefix(name, "./")
	if name == "" || strings.HasSuffix(name, "/") {
		return "", fmt.Errorf("%w: empty member", ErrUnsafePath)
	}
	if strings.ContainsRune(name, 0) {
		return "", fmt.Errorf("%w: NUL in member", ErrUnsafePath)
	}
	if strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("%w: absolute member", ErrUnsafePath)
	}
	clean := path.Clean(name)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("%w: %s", ErrUnsafePath, name)
	}
	return clean, nil
}

// splitSegments cuts a path into its non-empty segments.
func splitSegments(value string) []string {
	parts := strings.Split(value, "/")
	segments := parts[:0]
	for _, part := range parts {
		if part != "" {
			segments = append(segments, part)
		}
	}
	return segments
}
