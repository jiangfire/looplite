package preview

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

// A member is written below the extraction root. Only the bytes the header
// declares belong in the file.
func TestExtractedMemberStopsAtItsDeclaredLength(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := extractTarMember(strings.NewReader("hello, preview!"), root, "assets/js/app.js", 5); err != nil {
		t.Fatalf("extractTarMember: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(root, "assets", "js", "app.js"))
	if err != nil {
		t.Fatalf("read extracted file: %v", err)
	}
	if string(got) != "hello" {
		t.Fatalf("extracted body = %q, want only the declared 5 bytes", got)
	}
}

// A body that ends before the header says so is a mismatch.
func TestExtractedMemberReportsShortBody(t *testing.T) {
	t.Parallel()
	err := extractTarMember(strings.NewReader("abc"), t.TempDir(), "index.html", 10)
	if err == nil || err.Error() != "extracted index.html size mismatch" {
		t.Fatalf("err = %v, want the size mismatch", err)
	}
}

// The extraction root is empty when it starts, so a file that is already
// there means the archive holds a duplicate.
func TestExtractedMemberRefusesToOverwrite(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := extractTarMember(strings.NewReader("new"), root, "index.html", 3)
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("err = %v, want fs.ErrExist", err)
	}
}

// A regular file cannot hold the directory of a later member, so the
// extraction fails before anything is written.
func TestExtractedMemberNeedsADirectoryForItsParent(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "assets"), []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := extractTarMember(strings.NewReader("body"), root, "assets/app.js", 4)
	if err == nil {
		t.Fatal("a regular file was accepted as the parent directory")
	}
	if strings.Contains(err.Error(), "size mismatch") {
		t.Fatalf("err = %v, want the directory error and not the size mismatch", err)
	}
	got, readErr := os.ReadFile(filepath.Join(root, "assets"))
	if readErr != nil || string(got) != "file" {
		t.Fatalf("the existing file changed: %q, %v", got, readErr)
	}
}

// A read failure is reported as itself, so the caller can tell it apart
// from a mismatch.
func TestExtractedMemberPassesTheReadErrorOn(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	readErr := errors.New("zstd: corrupt input")
	body := io.MultiReader(strings.NewReader("ab"), iotest.ErrReader(readErr))
	err := extractTarMember(body, root, "index.html", 10)
	if !errors.Is(err, readErr) {
		t.Fatalf("err = %v, want the read error and not the size mismatch", err)
	}
	// The file is created before the copy fails. ExtractTarZst removes the
	// whole temporary root afterwards, so here only the bytes that were read
	// before the error are left.
	got, statErr := os.ReadFile(filepath.Join(root, "index.html"))
	if statErr != nil || string(got) != "ab" {
		t.Fatalf("partial file = %q, %v; want the bytes read before the error", got, statErr)
	}
}
