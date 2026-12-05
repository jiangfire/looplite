package preview

import "testing"

// The entry document of a bundle has to be one of the files that were
// archived. The comparison is exact: a file in a subdirectory does not stand
// in for the same name at the root.
func TestIndexLookupMatchesOnlyTheExactFile(t *testing.T) {
	archived := []fileEntry{
		{name: "assets/app.js"},
		{name: "index.html"},
		{name: "pages/about/index.html"},
	}
	cases := []struct {
		label string
		index string
		want  bool
	}{
		{label: "the root document", index: "index.html", want: true},
		{label: "a document in a subdirectory", index: "pages/about/index.html", want: true},
		{label: "a document that was not archived", index: "home.html", want: false},
		{label: "a different letter case", index: "INDEX.html", want: false},
		{label: "a directory", index: "assets", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			if got := containsIndex(archived, tc.index); got != tc.want {
				t.Fatalf("containsIndex(%q) = %v, want %v", tc.index, got, tc.want)
			}
		})
	}
	if containsIndex(nil, "index.html") {
		t.Fatal("an empty archive must not hold an entry document")
	}
}
