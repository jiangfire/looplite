package preview

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// A directory entry has no file behind it, so the download skips it.
func TestDownloadNameSkipsDirectoryEntries(t *testing.T) {
	name, skip, err := downloadEntryName(&tar.Header{Name: "assets/", Typeflag: tar.TypeDir})
	if err != nil || !skip || name != "" {
		t.Fatalf("directory entry = (%q, %v, %v), want it skipped", name, skip, err)
	}
}

// Everything that is not a plain file is refused, including a regular entry
// that carries a link target.
func TestDownloadNameRefusesEverythingButPlainFiles(t *testing.T) {
	refused := []*tar.Header{
		{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "index.html"},
		{Name: "hard", Typeflag: tar.TypeLink, Linkname: "index.html"},
		{Name: "fifo", Typeflag: tar.TypeFifo},
		{Name: "reg-with-link", Typeflag: tar.TypeReg, Linkname: "index.html"},
	}
	for _, hdr := range refused {
		name, skip, err := downloadEntryName(hdr)
		if err != ErrUnsupportedEntry || skip || name != "" {
			t.Fatalf("%s = (%q, %v, %v), want a bare ErrUnsupportedEntry", hdr.Name, name, skip, err)
		}
	}
}

// A regular file keeps its path inside the bundle.
func TestDownloadNameCleansRegularFiles(t *testing.T) {
	for _, kind := range []byte{tar.TypeReg, tar.TypeRegA} {
		name, skip, err := downloadEntryName(&tar.Header{Name: "./assets/app.js", Typeflag: kind})
		if err != nil || skip || name != "assets/app.js" {
			t.Fatalf("type %v = (%q, %v, %v), want assets/app.js", kind, name, skip, err)
		}
	}
	if _, _, err := downloadEntryName(&tar.Header{Name: "../escape.js", Typeflag: tar.TypeReg}); err == nil {
		t.Fatal("a member that leaves the bundle was accepted")
	}
}

// The member lands in the ZIP with its own path, the deflate method, the
// permissions of a plain file and the modification time of the archive.
func TestDownloadMemberIsWrittenAsDeflatedFile(t *testing.T) {
	modified := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	body := "body{color:red}"
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	hdr := &tar.Header{Name: "assets/app.css", Size: int64(len(body)), ModTime: modified}
	if err := copyDownloadMember(context.Background(), zw, strings.NewReader(body), "assets/app.css", hdr); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	zr, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 1 {
		t.Fatalf("the archive holds %d members, want 1", len(zr.File))
	}
	file := zr.File[0]
	if file.Name != "assets/app.css" {
		t.Fatalf("member name = %q", file.Name)
	}
	if file.Method != zip.Deflate {
		t.Fatalf("member method = %d, want deflate", file.Method)
	}
	if file.Mode().Perm() != 0o644 {
		t.Fatalf("member mode = %v, want 0644", file.Mode().Perm())
	}
	if !file.Modified.Equal(modified) {
		t.Fatalf("member time = %v, want %v", file.Modified, modified)
	}
	reader, err := file.Open()
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil || string(got) != body {
		t.Fatalf("member body = %q, %v", got, err)
	}
}

// A member whose body is shorter than the header claims is a mismatch, not
// a truncated file.
func TestDownloadMemberRefusesShortBody(t *testing.T) {
	zw := zip.NewWriter(io.Discard)
	hdr := &tar.Header{Name: "index.html", Size: 10}
	err := copyDownloadMember(context.Background(), zw, strings.NewReader("short"), "index.html", hdr)
	if err == nil || err.Error() != `preview file "index.html" size mismatch` {
		t.Fatalf("err = %v, want the size mismatch", err)
	}
}

// A cancelled request stops the copy.
func TestDownloadMemberStopsOnCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	zw := zip.NewWriter(io.Discard)
	hdr := &tar.Header{Name: "index.html", Size: 2}
	err := copyDownloadMember(ctx, zw, strings.NewReader("ok"), "index.html", hdr)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
