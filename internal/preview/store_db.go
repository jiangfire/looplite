package preview

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

// DBStore keeps the tar.zst bundle of a preview in the database (sqlite in
// tests). Serving reads the blob back out and extracts the wanted member in
// memory, so no API instance needs a shared disk.
type DBStore struct {
	repo BlobRepository
}

// NewDBStore wires a database backed bundle store.
func NewDBStore(st BlobRepository) *DBStore {
	return &DBStore{repo: st}
}

// Put reads the bundle, checks its length and digest and stores it under the
// digest of its own bytes. The key is only a hint: the content address of
// the blob wins, so the same bundle uploaded twice is stored once.
func (s *DBStore) Put(ctx context.Context, key string, src io.Reader, size int64, sha256Hex string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := readBundle(src, size)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	if sha256Hex != "" && !strings.EqualFold(digest, sha256Hex) {
		return errors.New("preview object sha256 mismatch")
	}
	return s.repo.PutPreviewBlob(ContentKey(digest), data)
}

// readBundle reads a bundle from src. A size of zero means "until the end
// of the stream"; otherwise the stream has to hold exactly size bytes.
func readBundle(src io.Reader, size int64) ([]byte, error) {
	if size <= 0 {
		data, err := io.ReadAll(src)
		if err != nil {
			return nil, fmt.Errorf("read preview blob: %w", err)
		}
		return data, nil
	}
	data, err := io.ReadAll(io.LimitReader(src, size+1))
	if err != nil {
		return nil, fmt.Errorf("read preview blob: %w", err)
	}
	if int64(len(data)) != size {
		return nil, fmt.Errorf("preview object size mismatch: got %d want %d", len(data), size)
	}
	return data, nil
}

// Open reads a stored bundle back. The bundle is copied into memory, so the
// caller can seek in it.
func (s *DBStore) Open(ctx context.Context, key string) (io.ReadSeekCloser, Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, Object{}, err
	}
	data, size, ok := s.repo.PreviewBlob(ContentKey(key))
	if !ok {
		return nil, Object{}, fmt.Errorf("%w: blob %s", ErrPreviewNotFound, key)
	}
	return memBlob{bytes.NewReader(data)}, Object{Key: key, SHA256: ContentKey(key), Size: size}, nil
}

// Delete removes a stored bundle.
func (s *DBStore) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.repo.DeletePreviewBlob(ContentKey(key))
}
