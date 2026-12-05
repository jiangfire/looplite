package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"

	"looplite/internal/application"
)

// The tool schema of an operation the contract does not document still has to
// be a usable JSON schema, because the catalog and the contract are written
// independently of each other.
func TestToolInputSchemaCoversAnUndocumentedOperation(t *testing.T) {
	op := application.Operation{
		Name:        "work_orders_publish",
		Description: "Publish a work order",
		Method:      "POST",
		Path:        "/api/work-orders/{id}/publish",
	}
	schema := ToolInputSchema(op)
	if schema["type"] != "object" {
		t.Fatalf("schema type = %#v", schema["type"])
	}
	if _, err := json.Marshal(schema); err != nil {
		t.Fatalf("schema is not serialisable: %v", err)
	}
	properties, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("schema properties = %#v", schema["properties"])
	}
	path, ok := properties["path"].(map[string]any)
	if !ok {
		t.Fatalf("schema path property = %#v", properties["path"])
	}
	fields, _ := path["properties"].(map[string]any)
	if _, ok := fields["id"]; !ok {
		t.Fatalf("path fields = %#v", fields)
	}
	if _, ok := properties["body"]; !ok {
		t.Fatalf("schema body property = %#v", properties["body"])
	}
	if err := ValidateToolInput(op, map[string]any{"path": map[string]any{"id": "order-1"}}); err != nil {
		t.Fatalf("a documented path parameter was rejected: %v", err)
	}
	if err := ValidateToolInput(op, map[string]any{}); err == nil {
		t.Fatal("a missing path parameter was accepted")
	}
}

func TestToolInputSchemaOfTheHealthOperation(t *testing.T) {
	op := application.Operation{
		Name:     "health_get",
		Method:   "GET",
		Path:     "/api/health",
		ReadOnly: true,
	}
	schema := ToolInputSchema(op)
	if schema["type"] != "object" {
		t.Fatalf("schema type = %#v", schema["type"])
	}
	properties, _ := schema["properties"].(map[string]any)
	if _, ok := properties["query"]; !ok {
		t.Fatalf("schema query property = %#v", properties["query"])
	}
	if err := ValidateToolInput(op, map[string]any{}); err != nil {
		t.Fatalf("an empty argument set was rejected: %v", err)
	}
}

// A tool schema must never carry a member outside the documented set.
func TestValidateToolInputRejectsAnUndocumentedMember(t *testing.T) {
	op := application.Operation{Name: "health_get", Method: "GET", Path: "/api/health"}
	err := ValidateToolInput(op, map[string]any{"unexpected": "value"})
	if err == nil {
		t.Fatal("an undocumented member was accepted")
	}
	if !strings.Contains(err.Error(), "not a documented parameter") {
		t.Fatalf("error = %v", err)
	}
}

// A PATCH operation carries a request body like POST and PUT do. When the
// schema builder skipped PATCH (found on the walk: update_work_order rejected
// every tool call that carried a payload), the whole agent write-back loop
// was unusable on the MCP exit while the HTTP exit accepted the same call.
func TestToolInputSchemaDocumentsTheBodyOfPatchOperations(t *testing.T) {
	var patchOps []application.Operation
	for _, op := range application.PublicOperations() {
		if op.Method != "PATCH" {
			continue
		}
		patchOps = append(patchOps, op)
	}
	if len(patchOps) == 0 {
		t.Fatal("the catalog has no PATCH operation to test")
	}
	for _, op := range patchOps {
		schema := ToolInputSchema(op)
		properties, _ := schema["properties"].(map[string]any)
		body, ok := properties["body"].(map[string]any)
		if !ok {
			t.Fatalf("%s: the body container is not documented: %#v", op.Name, properties)
		}
		fields, _ := body["properties"].(map[string]any)
		for _, name := range []string{"expectedVersion", "action", "body"} {
			if _, ok := fields[name]; !ok {
				t.Fatalf("%s: body field %q is not documented: %#v", op.Name, name, fields)
			}
		}
		input := map[string]any{
			"path": map[string]any{"id": "wo-1"},
			"body": map[string]any{
				"expectedVersion": float64(2),
				"action":          "start",
				"body":            "progress note",
			},
		}
		if err := ValidateToolInput(op, input); err != nil {
			t.Fatalf("%s: a documented payload was rejected: %v", op.Name, err)
		}
	}
}

// The operation catalog and the HTTP contract are written independently, so a
// published operation can name a path the contract does not know yet. The
// schema of such an operation still has to be a valid JSON schema.
func TestToolInputSchemaIsValidForEveryPublishedOperation(t *testing.T) {
	for _, op := range application.PublicOperations() {
		schema := ToolInputSchema(op)
		if schema["type"] != "object" {
			t.Fatalf("%s: schema type = %#v", op.Name, schema["type"])
		}
		if _, err := json.Marshal(schema); err != nil {
			t.Fatalf("%s: %v", op.Name, err)
		}
	}
}

// The contract that ships with the platform documents the service-level
// endpoints. Every operation the platform publishes has to be reachable
// through it, and no control-plane route may leak into it.
func TestContractDoesNotLeakInternalControlPlaneRoutes(t *testing.T) {
	contract := httpContract()
	paths, ok := contract["paths"].(map[string]any)
	if !ok {
		t.Fatalf("the contract has no paths: %#v", contract["paths"])
	}
	for path := range paths {
		for _, marker := range internalRouteMarkers {
			if strings.Contains(path, marker) {
				t.Fatalf("the contract documents the internal route %q", path)
			}
		}
	}
}
