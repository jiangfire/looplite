package mcpserver

import (
	"reflect"
	"testing"

	"looplite/internal/application"
)

// sampleContract is a small contract document used to exercise the schema
// helpers without depending on the endpoints the platform happens to
// document today.
var sampleContract = map[string]any{
	"paths": map[string]any{
		"/api/issues/{issueId}": map[string]any{
			"parameters": []any{
				map[string]any{"name": "issueId", "in": "path", "required": true},
			},
			"get": map[string]any{
				"operationId": "getIssue",
				"parameters": []any{
					map[string]any{"name": "verbose", "in": "query", "description": "include the body"},
				},
			},
			"patch": map[string]any{
				"operationId": "patchIssue",
			},
		},
		"/api/repositories": map[string]any{
			"delete": map[string]any{
				"operationId": "deleteRepository",
				"parameters": []any{
					map[string]any{"$ref": "#/components/parameters/RepositoryID"},
				},
			},
		},
		"/api/drafts": map[string]any{
			"post": map[string]any{
				"operationId": "createDraft",
				"requestBody": map[string]any{
					"required": true,
					"content": map[string]any{
						"application/json": map[string]any{
							"schema": map[string]any{
								"type":     "object",
								"required": []any{"title"},
								"properties": map[string]any{
									"title": map[string]any{"type": "string"},
								},
							},
						},
					},
				},
			},
		},
	},
	"components": map[string]any{
		"parameters": map[string]any{
			"RepositoryID": map[string]any{"name": "id", "in": "query", "required": true},
		},
	},
}

func TestContractOperationIgnoresTheNameOfAPathParameter(t *testing.T) {
	// The contract documents /api/issues/{issueId}; a manifest may use {id}.
	route, method := contractOperation(sampleContract, application.Operation{Method: "GET", Path: "/api/issues/{id}"})
	if route == nil || method == nil {
		t.Fatalf("renamed path parameter not matched: route=%v method=%v", route != nil, method != nil)
	}
	if got := method["operationId"]; got != "getIssue" {
		t.Fatalf("operationId = %v", got)
	}
	if _, ok := route["parameters"].([]any); !ok {
		t.Fatalf("route-level parameters missing: %#v", route["parameters"])
	}
}

func TestContractOperationReportsAnUndocumentedRoute(t *testing.T) {
	route, method := contractOperation(sampleContract, application.Operation{Method: "GET", Path: "/api/no-such-route/{id}"})
	if route != nil || method != nil {
		t.Fatalf("undocumented route matched: %v %v", route, method)
	}
}

func TestContractOperationKeepsTheRouteOfAnUndocumentedMethod(t *testing.T) {
	// The route exists but has no PATCH operation: keep the route, drop the
	// method.
	route, method := contractOperation(sampleContract, application.Operation{Method: "PUT", Path: "/api/issues/{id}"})
	if route == nil {
		t.Fatal("documented route not found")
	}
	if method != nil {
		t.Fatalf("undocumented method matched: %#v", method)
	}
}

func TestQueryParameterSchemaMergesRouteAndMethodParameters(t *testing.T) {
	route, method := contractOperation(sampleContract, application.Operation{Method: "GET", Path: "/api/issues/{id}"})
	fields, required := queryParameterSchema(sampleContract, route, method)
	want := map[string]any{"verbose": map[string]any{"type": "string", "description": "include the body"}}
	if !reflect.DeepEqual(fields, want) {
		t.Fatalf("fields = %#v", fields)
	}
	if len(required) != 0 {
		t.Fatalf("required = %#v", required)
	}
}

func TestQueryParameterSchemaFollowsAContractReference(t *testing.T) {
	// deleteRepository declares its required id query parameter through $ref.
	route, method := contractOperation(sampleContract, application.Operation{Method: "DELETE", Path: "/api/repositories"})
	fields, required := queryParameterSchema(sampleContract, route, method)
	if !reflect.DeepEqual(fields, map[string]any{"id": map[string]any{"type": "string"}}) {
		t.Fatalf("fields = %#v", fields)
	}
	if !reflect.DeepEqual(required, []string{"id"}) {
		t.Fatalf("required = %#v", required)
	}
}

func TestQueryParameterSchemaWithoutAContract(t *testing.T) {
	fields, required := queryParameterSchema(sampleContract, nil, nil)
	if len(fields) != 0 || len(required) != 0 {
		t.Fatalf("fields=%v required=%v", fields, required)
	}
}

func TestQueryParameterSchemaSkipsPathParametersAndNamelessOnes(t *testing.T) {
	route := map[string]any{"parameters": []any{
		map[string]any{"name": "path", "in": "query", "required": true},
		map[string]any{"name": "id", "in": "path", "required": true},
	}}
	method := map[string]any{"parameters": []any{
		map[string]any{"name": "limit", "in": "query", "description": "page size"},
		map[string]any{"name": "", "in": "query", "required": true},
	}}
	fields, required := queryParameterSchema(sampleContract, route, method)
	want := map[string]any{
		"path":  map[string]any{"type": "string"},
		"limit": map[string]any{"type": "string", "description": "page size"},
	}
	if !reflect.DeepEqual(fields, want) {
		t.Fatalf("fields = %#v", fields)
	}
	if !reflect.DeepEqual(required, []string{"path"}) {
		t.Fatalf("required = %#v", required)
	}
}

func TestRequestBodySchemaReadsTheDocumentedBody(t *testing.T) {
	_, method := contractOperation(sampleContract, application.Operation{Method: "POST", Path: "/api/drafts"})
	body := requestBodySchema(sampleContract, method)
	properties, _ := body["properties"].(map[string]any)
	if _, ok := properties["title"]; !ok {
		t.Fatalf("body properties = %#v", body["properties"])
	}
	if !bodyRequired(sampleContract, method) {
		t.Fatal("the documented body is not marked as required")
	}
}

func TestRequestBodySchemaFallsBackForAnUndocumentedBody(t *testing.T) {
	_, method := contractOperation(sampleContract, application.Operation{Method: "POST", Path: "/api/no-such-route"})
	body := requestBodySchema(sampleContract, method)
	if body["description"] == nil {
		t.Fatalf("body = %#v", body)
	}
	if bodyRequired(sampleContract, method) {
		t.Fatal("an undocumented body must not be required")
	}
}

func TestResolveRefsFollowsLocalReferences(t *testing.T) {
	resolved, ok := resolveRefs(sampleContract, map[string]any{"$ref": "#/components/parameters/RepositoryID"}, 0).(map[string]any)
	if !ok {
		t.Fatal("the reference was not resolved to an object")
	}
	if resolved["name"] != "id" {
		t.Fatalf("resolved = %#v", resolved)
	}
}

func TestResolveRefsStopsAtTheDepthLimit(t *testing.T) {
	deep := map[string]any{"$ref": "#/components/parameters/RepositoryID"}
	if got := resolveRefs(sampleContract, deep, maxRefDepth+1); len(contractObject(got)) != 0 {
		t.Fatalf("resolved = %#v", got)
	}
}
