package repo

// Tests of the project registry (A5): the write is checked at the door, a
// project keeps its creation moment across edits, and the list is ordered by
// name.

import (
	"testing"

	"looplite/internal/domain"
)

func TestProjectIsCheckedAtTheDoor(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if err := store.PutProject(domain.Project{Name: "no id"}); err == nil {
		t.Fatal("a project without an id was stored")
	}
	if err := store.PutProject(domain.Project{ID: "p"}); err == nil {
		t.Fatal("a project without a name was stored")
	}
}

func TestProjectRoundTrip(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if err := store.PutProject(domain.Project{ID: "beta", Name: "Beta"}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutProject(domain.Project{ID: "alpha", Name: "Alpha", Description: "first"}); err != nil {
		t.Fatal(err)
	}

	project, found := store.Project("alpha")
	if !found || project.Name != "Alpha" || project.Description != "first" {
		t.Fatalf("project = %+v", project)
	}
	if _, found := store.Project("ghost"); found {
		t.Fatal("a ghost project was found")
	}

	projects := store.Projects()
	if len(projects) != 2 || projects[0].ID != "alpha" || projects[1].ID != "beta" {
		t.Fatalf("projects = %+v, want two ordered by name", projects)
	}

	// The creation moment survives an edit; the name and the description
	// change.
	first := projects[0].CreatedAt
	if err := store.PutProject(domain.Project{ID: "alpha", Name: "Alpha renamed"}); err != nil {
		t.Fatal(err)
	}
	edited, _ := store.Project("alpha")
	if edited.Name != "Alpha renamed" {
		t.Fatalf("edited name = %q", edited.Name)
	}
	if edited.Description != "" {
		t.Fatalf("the description survived: %q", edited.Description)
	}
	if !edited.CreatedAt.Equal(first) {
		t.Fatalf("created = %v, want %v", edited.CreatedAt, first)
	}
}
