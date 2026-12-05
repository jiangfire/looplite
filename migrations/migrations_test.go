package migrations

import (
	"testing"

	"looplite/internal/repo"
)

func TestScriptsAreOrderedAndComplete(t *testing.T) {
	list, err := Scripts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) == 0 {
		t.Fatal("no scripts found")
	}
	for i := 1; i < len(list); i++ {
		if list[i].Version <= list[i-1].Version {
			t.Fatalf("scripts are not ordered: %v then %v", list[i-1].Version, list[i].Version)
		}
	}
	if list[0].Version != 1 || list[0].Name != "baseline" {
		t.Fatalf("first script = %03d_%s", list[0].Version, list[0].Name)
	}
}

func TestApplyIsIdempotent(t *testing.T) {
	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	first, err := Apply(store.DB)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) == 0 {
		t.Fatal("the first run applied nothing")
	}

	second, err := Apply(store.DB)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 0 {
		t.Fatalf("the second run applied %v again", second)
	}
}

func TestSplitStatementsKeepsSemicolonsInsideStrings(t *testing.T) {
	body := `
-- a comment with a ; semicolon
CREATE TABLE a (x text); /* block ; comment */
INSERT INTO a VALUES ('it''s; fine');
`
	statements := splitStatements(body)
	if len(statements) != 2 {
		t.Fatalf("split into %d statements: %v", len(statements), statements)
	}
}
