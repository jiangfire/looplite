package preview

import (
	"bytes"
	"context"
	"io"
	"strings"
	"time"
)

// Object describes a bundle that was read back from the store.
type Object struct {
	// Key is the address the bundle was stored under.
	Key string
	// SHA256 is the hex digest of the stored bytes.
	SHA256 string
	// Size is the number of stored bytes.
	Size int64
}

// Store keeps the compressed bundle of a work order. The production
// implementation keeps tar.zst in MySQL, so every API instance can serve the
// same preview without a shared disk.
type Store interface {
	// Put writes the bytes of a bundle. size is the expected length; a value
	// of zero means "until the end of the stream". sha256 is the expected hex
	// digest; an empty value skips the digest check.
	Put(ctx context.Context, key string, src io.Reader, size int64, sha256 string) error
	// Open returns a reader over the stored bundle together with its
	// metadata.
	Open(ctx context.Context, key string) (io.ReadSeekCloser, Object, error)
	// Delete removes the bundle.
	Delete(ctx context.Context, key string) error
}

// memBlob is a bundle that lives in memory. It satisfies io.ReadSeekCloser,
// which the store contract asks for.
type memBlob struct{ *bytes.Reader }

func (memBlob) Close() error { return nil }

// ContentKey is the content address of a bundle: the lowercase hex SHA-256
// of its bytes.
func ContentKey(sha256Hex string) string {
	return strings.ToLower(strings.TrimSpace(sha256Hex))
}

// Limits bound a single archive. A field left at zero means "take the value
// from the policy".
type Limits struct {
	// MaxFiles is the number of regular files the archive may hold.
	MaxFiles int
	// MaxCompressed is the size of the compressed stream.
	MaxCompressed int64
	// MaxExpanded is the total size of the files inside the archive.
	MaxExpanded int64
}

// withDefaults fills the empty fields of the limits from the policy.
func (l Limits) withDefaults(cfg Config) Limits {
	filled := Limits{
		MaxFiles:      cfg.MaxFiles,
		MaxCompressed: cfg.MaxCompressed,
		MaxExpanded:   cfg.MaxExpanded,
	}
	if l.MaxFiles > 0 {
		filled.MaxFiles = l.MaxFiles
	}
	if l.MaxCompressed > 0 {
		filled.MaxCompressed = l.MaxCompressed
	}
	if l.MaxExpanded > 0 {
		filled.MaxExpanded = l.MaxExpanded
	}
	return filled
}

// Result is the outcome of a successful static archive.
type Result struct {
	// StorageKey addresses the bundle in the store.
	StorageKey string
	// SHA256 is the hex digest of the compressed bytes.
	SHA256 string
	// CompressedSize is the length of the compressed stream.
	CompressedSize int64
	// ExpandedSize is the total size of the files inside the archive.
	ExpandedSize int64
	// FileCount is the number of regular files in the archive.
	FileCount int
	// EntryFile is the path of the entry document inside the archive.
	EntryFile string
}

// Clock returns the current time. Tests replace it so that hold and TTL
// checks do not have to sleep.
type Clock func() time.Time

// utcNow is the clock the service uses unless a test replaces it.
func utcNow() time.Time { return time.Now().UTC() }
