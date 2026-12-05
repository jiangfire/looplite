package preview

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tarZstFixture writes a few files into a temporary directory and returns
// them as archive entries.
func tarZstFixture(t *testing.T, names ...string) []fileEntry {
	t.Helper()
	dir := t.TempDir()
	entries := make([]fileEntry, 0, len(names))
	for _, name := range names {
		body := []byte("content of " + name)
		abs := filepath.Join(dir, name)
		if err := os.WriteFile(abs, body, 0o644); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, fileEntry{abs: abs, name: name, mode: 0o644, size: int64(len(body))})
	}
	return entries
}

// The digest and the length the writer reports have to describe the bytes it
// actually wrote, not the bytes it was handed.
func TestTarZstWriterDescribesItsOwnOutput(t *testing.T) {
	entries := tarZstFixture(t, "index.html", "app.js")
	var buf bytes.Buffer
	digest, written, err := writeTarZst(&buf, entries, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256(buf.Bytes())
	if digest != hex.EncodeToString(want[:]) {
		t.Fatalf("digest %s does not describe the written bytes", digest)
	}
	if written != int64(buf.Len()) || written == 0 {
		t.Fatalf("reported length %d, stream holds %d", written, buf.Len())
	}

	limits := Limits{MaxFiles: 10, MaxCompressed: 1 << 20, MaxExpanded: 1 << 20}
	inspected, err := InspectTarZst(bytes.NewReader(buf.Bytes()), "index.html", limits)
	if err != nil {
		t.Fatal(err)
	}
	if inspected.SHA256 != digest || inspected.CompressedSize != written || inspected.FileCount != len(entries) {
		t.Fatalf("inspection disagrees with the writer: %+v", inspected)
	}
}

// The compressed stream is capped while it is written, not afterwards.
func TestTarZstWriterEnforcesCompressedCap(t *testing.T) {
	var buf bytes.Buffer
	_, _, err := writeTarZst(&buf, tarZstFixture(t, "index.html", "app.js"), 8)
	if !errors.Is(err, ErrLimitExceeded) {
		t.Fatalf("oversized stream = %v, want ErrLimitExceeded", err)
	}
}

// A file that disappears between the walk and the write is an error, never
// a silently truncated member.
func TestTarZstWriterReportsMissingSource(t *testing.T) {
	entries := []fileEntry{{abs: filepath.Join(t.TempDir(), "gone.html"), name: "gone.html", mode: 0o644, size: 1}}
	var buf bytes.Buffer
	if _, _, err := writeTarZst(&buf, entries, 0); err == nil {
		t.Fatal("missing source file was accepted")
	}
}

// The expanded limit counts the uncompressed files. A bundle that exactly
// reaches the limit is still accepted.
func TestTarZstInspectorEnforcesExpandedCap(t *testing.T) {
	entries := tarZstFixture(t, "index.html", "app.js")
	var total int64
	for _, entry := range entries {
		total += entry.size
	}
	var buf bytes.Buffer
	if _, _, err := writeTarZst(&buf, entries, 0); err != nil {
		t.Fatal(err)
	}
	limits := Limits{MaxFiles: 10, MaxCompressed: 1 << 20, MaxExpanded: total}
	if _, err := InspectTarZst(bytes.NewReader(buf.Bytes()), "index.html", limits); err != nil {
		t.Fatalf("a bundle at the limit was refused: %v", err)
	}
	limits.MaxExpanded = total - 1
	_, err := InspectTarZst(bytes.NewReader(buf.Bytes()), "index.html", limits)
	if !errors.Is(err, ErrLimitExceeded) || !strings.Contains(err.Error(), "expanded size") {
		t.Fatalf("oversized bundle = %v, want the expanded size limit", err)
	}
}
