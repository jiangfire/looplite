package repo

// Tests of the flow template store: publishing adds a version, one version
// is current, and the versions of the past stay readable.

import (
	"errors"
	"testing"

	"looplite/internal/domain"
	"looplite/internal/workflow"
)

// deliveryTemplate builds a minimal valid template with a marker in the
// description, so a test can tell versions apart.
func deliveryTemplate(id, marker string) domain.WorkflowDefinition {
	return domain.WorkflowDefinition{
		ID: id, Name: "交付流程", Description: marker,
		Nodes: []domain.WorkflowNode{
			{ID: "work", Name: "实现", Type: workflow.NodeAgent, DefaultTarget: "gate",
				Acceptance: []domain.AcceptanceItem{{ID: "a1", Title: "构建通过", Required: true}}},
			{ID: "gate", Name: "交付确认", Type: workflow.NodeApproval, TaskPrompt: "确认交付物"},
		},
	}
}

func TestPublishFlowTemplateVersions(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	first, err := store.PublishFlowTemplate(deliveryTemplate("tpl-a", "v1 内容"), "user:admin")
	if err != nil {
		t.Fatal(err)
	}
	if first.Version != 1 || first.Status != "published" {
		t.Fatalf("first publish = v%d %q", first.Version, first.Status)
	}

	second, err := store.PublishFlowTemplate(deliveryTemplate("tpl-a", "v2 内容"), "user:admin")
	if err != nil {
		t.Fatal(err)
	}
	if second.Version != 2 {
		t.Fatalf("second publish = v%d, want 2", second.Version)
	}

	// The current version is the new one.
	current, found := store.FlowTemplate("tpl-a")
	if !found || current.Version != 2 || current.Description != "v2 内容" {
		t.Fatalf("current = v%d %q, found=%v", current.Version, current.Description, found)
	}
	// The old version stays readable: an order that locked it keeps its
	// baseline.
	old, found := store.FlowTemplateAt("tpl-a", 1)
	if !found || old.Description != "v1 内容" {
		t.Fatalf("v1 = %q, found=%v", old.Description, found)
	}
	// Exactly one current version.
	versions := store.FlowTemplateVersions("tpl-a")
	if len(versions) != 2 || versions[0].Version != 2 || versions[1].Version != 1 {
		t.Fatalf("versions = %+v", versions)
	}

	// A listing returns the current version of every template.
	if _, err := store.PublishFlowTemplate(deliveryTemplate("tpl-b", "另一模板"), "user:admin"); err != nil {
		t.Fatal(err)
	}
	list := store.FlowTemplates()
	if len(list) != 2 || list[0].ID != "tpl-a" || list[0].Version != 2 || list[1].ID != "tpl-b" {
		t.Fatalf("list = %+v", list)
	}
}

func TestPublishFlowTemplateRefusesAnInvalidTemplate(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	broken := deliveryTemplate("tpl-broken", "broken")
	broken.Nodes[0].DefaultTarget = "ghost"
	if _, err := store.PublishFlowTemplate(broken, "user:admin"); !errors.Is(err, workflow.ErrInvalidTemplate) {
		t.Fatalf("publish broken = %v, want ErrInvalidTemplate", err)
	}
	// Nothing was stored.
	if _, found := store.FlowTemplate("tpl-broken"); found {
		t.Fatal("an invalid template was stored")
	}
}

func TestWorkOrderLocksItsTemplateVersion(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	published, err := store.PublishFlowTemplate(deliveryTemplate("tpl-lock", "v1"), "user:admin")
	if err != nil {
		t.Fatal(err)
	}
	// A work order is created against the current version.
	order := domain.WorkOrder{
		ID: "wo-lock", ProjectID: "p1", Number: 1, Title: "lock test",
		FlowTemplateID: published.ID, FlowTemplateVersion: published.Version,
		FlowNodeID: "work", Status: domain.WorkOrderOpen, Version: 1,
	}
	if err := store.PutWorkOrder(order); err != nil {
		t.Fatal(err)
	}

	// The template moves on; the order's baseline does not.
	if _, err := store.PublishFlowTemplate(deliveryTemplate("tpl-lock", "v2 改了验收"), "user:admin"); err != nil {
		t.Fatal(err)
	}
	stored, found := store.WorkOrder("wo-lock")
	if !found {
		t.Fatal("the work order is gone")
	}
	locked, found := store.FlowTemplateAt(stored.FlowTemplateID, stored.FlowTemplateVersion)
	if !found || locked.Description != "v1" {
		t.Fatalf("locked template = %q, found=%v", locked.Description, found)
	}
	current, _ := store.FlowTemplate("tpl-lock")
	if current.Description == locked.Description {
		t.Fatal("the new version did not change the template")
	}
}
