package web

import (
	"io/fs"
	"os"
	"sort"
	"strings"
	"testing"
)

// The embed list and the tree must name exactly the same files (AGENTS.md):
// a file in the tree but not in the list is never served, and a listed file
// missing from the tree fails the build. This test catches the first case.
func TestEmbedListMatchesTheTree(t *testing.T) {
	var embedded []string
	if err := fs.WalkDir(Files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			embedded = append(embedded, path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var onDisk []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasSuffix(name, ".go") {
			continue
		}
		onDisk = append(onDisk, name)
	}
	sort.Strings(embedded)
	sort.Strings(onDisk)
	if strings.Join(embedded, ",") != strings.Join(onDisk, ",") {
		t.Fatalf("embed list = %v, files on disk = %v", embedded, onDisk)
	}
}
