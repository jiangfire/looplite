package repo

// Tests of the resource repository: publishing adds a version, one version is
// current, old versions stay readable, and a work order's snapshot does not
// move when the repository publishes a newer one (D23).

import (
	"testing"
	"time"

	"looplite/internal/domain"
	"looplite/internal/workflow"
)

func TestPublishResourceVersions(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	first, err := store.PublishResource(domain.ResourceVersion{
		Type: domain.ResourceTypeCLIConfig, ID: "go-toolchain",
		Content: map[string]any{"go": "1.23"},
	}, "user:admin")
	if err != nil {
		t.Fatal(err)
	}
	if first.Version != 1 || !first.Current || first.PublishedAt.IsZero() {
		t.Fatalf("first publish = %+v", first)
	}

	second, err := store.PublishResource(domain.ResourceVersion{
		Type: domain.ResourceTypeCLIConfig, ID: "go-toolchain",
		Content: map[string]any{"go": "1.24"},
	}, "user:admin")
	if err != nil {
		t.Fatal(err)
	}
	if second.Version != 2 {
		t.Fatalf("second publish = v%d, want 2", second.Version)
	}

	// The current version is the new one; the old one stays readable.
	current, found := store.Resource(domain.ResourceTypeCLIConfig, "go-toolchain")
	if !found || current.Version != 2 {
		t.Fatalf("current = v%d, found=%v", current.Version, found)
	}
	old, found := store.ResourceAt(domain.ResourceTypeCLIConfig, "go-toolchain", 1)
	if !found || old.Version != 1 {
		t.Fatalf("v1 = %+v, found=%v", old, found)
	}
	if content, ok := old.Content.(map[string]any); !ok || content["go"] != "1.23" {
		t.Fatalf("v1 content = %+v", old.Content)
	}
	versions := store.ResourceVersions(domain.ResourceTypeCLIConfig, "go-toolchain")
	if len(versions) != 2 || versions[0].Version != 2 || versions[1].Version != 1 {
		t.Fatalf("versions = %+v", versions)
	}
}

func TestPublishResourceValidates(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if _, err := store.PublishResource(domain.ResourceVersion{
		Type: "plugin", ID: "x", Content: map[string]any{},
	}, "user:admin"); err == nil {
		t.Fatal("an unknown type was published")
	}
	if _, err := store.PublishResource(domain.ResourceVersion{
		Type: domain.ResourceTypeSkill, ID: "",
		Content: map[string]any{},
	}, "user:admin"); err == nil {
		t.Fatal("a resource without an id was published")
	}
	if _, err := store.PublishResource(domain.ResourceVersion{
		Type: domain.ResourceTypeSkill, ID: "x",
	}, "user:admin"); err == nil {
		t.Fatal("a resource without content was published")
	}
	if _, err := store.PublishResource(domain.ResourceVersion{
		Type: domain.ResourceTypeSkill, ID: "x", Content: map[string]any{},
		ProbeResult: &domain.MCPProbeResult{OK: true},
	}, "user:admin"); err == nil {
		t.Fatal("a skill carrying a probe result was published")
	}
}

func TestProbeResultIsStoredWithTheVersion(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	probed := domain.MCPProbeResult{
		OK: true, ToolCount: 4, Detail: "handshake ok",
		ProbedAt: time.Now().UTC().Truncate(time.Second),
	}
	if _, err := store.PublishResource(domain.ResourceVersion{
		Type: domain.ResourceTypeMCPServer, ID: "files",
		Content:     map[string]any{"url": "https://mcp.example.test/sse"},
		ProbeResult: &probed,
	}, "user:admin"); err != nil {
		t.Fatal(err)
	}
	got, found := store.Resource(domain.ResourceTypeMCPServer, "files")
	if !found || got.ProbeResult == nil {
		t.Fatalf("resource = %+v, found=%v", got, found)
	}
	if !got.ProbeResult.OK || got.ProbeResult.ToolCount != 4 || got.ProbeResult.Detail != "handshake ok" {
		t.Fatalf("probe = %+v", got.ProbeResult)
	}
}

func TestClaimSnapshotLocksResourceVersions(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	// A template whose work node needs the go toolchain.
	def := deliveryTemplate("tpl-res", "v1")
	def.Nodes[0].RequiredResources = []domain.ResourceRef{
		{Type: domain.ResourceTypeCLIConfig, ID: "go-toolchain"},
	}
	if _, err := store.PublishFlowTemplate(def, "user:admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.PublishResource(domain.ResourceVersion{
		Type: domain.ResourceTypeCLIConfig, ID: "go-toolchain",
		Content: map[string]any{"go": "1.23"},
	}, "user:admin"); err != nil {
		t.Fatal(err)
	}

	// The claim snapshot locks the current version (v1).
	template, found := store.FlowTemplate("tpl-res")
	if !found {
		t.Fatal("template missing")
	}
	snapshot, err := workflow.BuildNodeSnapshot(template, "work", store.ResolveCurrentVersion)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.RequiredResources) != 1 || snapshot.RequiredResources[0].Version != 1 {
		t.Fatalf("snapshot resources = %+v", snapshot.RequiredResources)
	}

	// The repository publishes v2 afterwards: the snapshot taken at claim time
	// does not move.
	if _, err := store.PublishResource(domain.ResourceVersion{
		Type: domain.ResourceTypeCLIConfig, ID: "go-toolchain",
		Content: map[string]any{"go": "1.24"},
	}, "user:admin"); err != nil {
		t.Fatal(err)
	}
	if snapshot.RequiredResources[0].Version != 1 {
		t.Fatalf("the snapshot moved with the repository: %+v", snapshot.RequiredResources)
	}
	// A new claim sees the new version.
	again, err := workflow.BuildNodeSnapshot(template, "work", store.ResolveCurrentVersion)
	if err != nil {
		t.Fatal(err)
	}
	if again.RequiredResources[0].Version != 2 {
		t.Fatalf("a new claim = %+v, want version 2", again.RequiredResources)
	}

	// A template that requires a resource the repository does not have fails
	// the claim loudly.
	def2 := deliveryTemplate("tpl-missing", "v1")
	def2.Nodes[0].RequiredResources = []domain.ResourceRef{
		{Type: domain.ResourceTypeSkill, ID: "ghost"},
	}
	if _, err := store.PublishFlowTemplate(def2, "user:admin"); err != nil {
		t.Fatal(err)
	}
	missing, _ := store.FlowTemplate("tpl-missing")
	if _, err := workflow.BuildNodeSnapshot(missing, "work", store.ResolveCurrentVersion); err == nil {
		t.Fatal("a claim against a missing resource succeeded")
	}
}

func TestResourcesListingFiltersByType(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	for _, seed := range []domain.ResourceVersion{
		{Type: domain.ResourceTypeCLIConfig, ID: "go-toolchain", Content: map[string]any{"go": "1.23"}},
		{Type: domain.ResourceTypeSkill, ID: "review-checklist", Content: map[string]any{"files": []string{"checklist.md"}}},
		{Type: domain.ResourceTypeMCPServer, ID: "files", Content: map[string]any{"url": "https://mcp.example.test"}},
	} {
		if _, err := store.PublishResource(seed, "user:admin"); err != nil {
			t.Fatal(err)
		}
	}

	all := store.Resources("")
	if len(all) != 3 {
		t.Fatalf("all = %+v", all)
	}
	skills := store.Resources(domain.ResourceTypeSkill)
	if len(skills) != 1 || skills[0].ID != "review-checklist" {
		t.Fatalf("skills = %+v", skills)
	}
}
