package preview

import (
	"archive/tar"
	"errors"
	"testing"
)

// Every member of a preview archive has to be a plain file. Directories are
// reported as "skip", everything else is refused.
func TestArchiveMemberKinds(t *testing.T) {
	t.Parallel()
	cases := []struct {
		label string
		head  tar.Header
		name  string
		skip  bool
	}{
		{label: "a directory", head: tar.Header{Name: "assets/", Typeflag: tar.TypeDir}, skip: true},
		{label: "a regular file", head: tar.Header{Name: "./assets/app.js", Typeflag: tar.TypeReg}, name: "assets/app.js"},
		{label: "a regular file without the modern flag", head: tar.Header{Name: "index.html", Typeflag: tar.TypeRegA}, name: "index.html"},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			name, skip, err := tarRegularMember(&tc.head)
			if err != nil {
				t.Fatalf("tarRegularMember: %v", err)
			}
			if name != tc.name || skip != tc.skip {
				t.Fatalf("got (%q, %v), want (%q, %v)", name, skip, tc.name, tc.skip)
			}
		})
	}
}

// A link is never a file. The archive is refused instead of following it.
func TestArchiveMemberLinksAreRefused(t *testing.T) {
	t.Parallel()
	for _, head := range []tar.Header{
		{Name: "index.html", Typeflag: tar.TypeSymlink, Linkname: "secret"},
		{Name: "index.html", Typeflag: tar.TypeLink, Linkname: "secret"},
	} {
		name, skip, err := tarRegularMember(&head)
		if !errors.Is(err, ErrUnsupportedEntry) || skip || name != "" {
			t.Fatalf("%v = (%q, %v, %v), want ErrUnsupportedEntry", head.Typeflag, name, skip, err)
		}
	}
}

// A member that leaves the archive root is refused as well.
func TestArchiveMemberOutsideTheRootIsRefused(t *testing.T) {
	t.Parallel()
	_, _, err := tarRegularMember(&tar.Header{Name: "../escape.html", Typeflag: tar.TypeReg})
	if !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("err = %v, want ErrUnsafePath", err)
	}
}

// The file count limit counts the regular members. A limit of zero means the
// archive may hold any number of files.
func TestFileCountLimit(t *testing.T) {
	t.Parallel()
	if err := checkTarFileCount(100, Limits{}); err != nil {
		t.Fatalf("a limit of zero must mean unlimited: %v", err)
	}
	if err := checkTarFileCount(2, Limits{MaxFiles: 2}); err != nil {
		t.Fatalf("a count at the limit must pass: %v", err)
	}
	err := checkTarFileCount(3, Limits{MaxFiles: 2})
	if !errors.Is(err, ErrLimitExceeded) || err.Error() != ErrLimitExceeded.Error()+": more than 2 files" {
		t.Fatalf("err = %v, want the file count limit", err)
	}
}

// The expanded size limit counts the uncompressed bytes. A limit of zero
// means the archive may be as large as it wants.
func TestExpandedSizeLimit(t *testing.T) {
	t.Parallel()
	if err := checkExpandedSize(1<<40, Limits{}); err != nil {
		t.Fatalf("a limit of zero must mean unlimited: %v", err)
	}
	if err := checkExpandedSize(10, Limits{MaxExpanded: 10}); err != nil {
		t.Fatalf("a size at the limit must pass: %v", err)
	}
	err := checkExpandedSize(11, Limits{MaxExpanded: 10})
	if !errors.Is(err, ErrLimitExceeded) || err.Error() != ErrLimitExceeded.Error()+": expanded size" {
		t.Fatalf("err = %v, want the expanded size limit", err)
	}
}
