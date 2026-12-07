package apidocs

import (
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

// serviceEndpoints are the endpoints the contract documents: the service
// level probes plus the work order, resource and token routes of the domain
// rebuild.
var serviceEndpoints = []string{
	"GET /api/health",
	"GET /api/openapi.yaml",
	"GET /api/work-orders",
	"POST /api/work-orders",
	"GET /api/work-orders/{id}",
	"PATCH /api/work-orders/{id}",
	"POST /api/work-orders/{id}/claim",
	"POST /api/work-orders/{id}/submit",
	"POST /api/work-orders/{id}/review",
	"POST /api/work-orders/{id}/comments",
	"POST /api/work-orders/{id}/outputs",
	"POST /api/work-orders/{id}/watchers",
	"GET /api/projects",
	"POST /api/projects",
	"PATCH /api/projects/{id}",
	"GET /api/users",
	"POST /api/users",
	"PATCH /api/users/{id}",
	"POST /api/users/{id}/password",
	"GET /api/schedule-rules",
	"POST /api/schedule-rules",
	"PATCH /api/schedule-rules/{id}",
	"DELETE /api/schedule-rules/{id}",
	"GET /api/issues",
	"POST /api/issues",
	"GET /api/issues/{id}",
	"PATCH /api/issues/{id}",
	"POST /api/issues/{id}/comments",
	"GET /api/notifications",
	"POST /api/notifications/{id}/read",
	"GET /api/resources",
	"POST /api/resources",
	"GET /api/resources/{type}/{id}",
	"GET /api/flow-templates",
	"POST /api/workflow-template-proposals",
	"GET /api/workflow-template-proposals",
	"GET /api/workflow-template-proposals/{id}",
	"PUT /api/workflow-template-proposals/{id}",
	"POST /api/workflow-template-proposals/{id}/rollback",
	"POST /api/auth/tokens",
	"GET /api/auth/tokens",
	"DELETE /api/auth/tokens/{id}",
}

func TestContractParsesAndDescribesTheServiceEndpoints(t *testing.T) {
	var contract struct {
		OpenAPI string `yaml:"openapi"`
		Info    struct {
			Title   string `yaml:"title"`
			Version string `yaml:"version"`
		} `yaml:"info"`
		Paths map[string]map[string]struct {
			OperationID string         `yaml:"operationId"`
			Summary     string         `yaml:"summary"`
			Responses   map[string]any `yaml:"responses"`
		} `yaml:"paths"`
	}
	if err := yaml.Unmarshal(OpenAPI, &contract); err != nil {
		t.Fatalf("contract does not parse: %v", err)
	}
	if !strings.HasPrefix(contract.OpenAPI, "3.1") {
		t.Fatalf("contract version = %q, want an OpenAPI 3.1 document", contract.OpenAPI)
	}
	if contract.Info.Title == "" || contract.Info.Version == "" {
		t.Fatalf("contract info is incomplete: %+v", contract.Info)
	}

	documented := map[string]bool{}
	operationIDs := map[string]bool{}
	for route, methods := range contract.Paths {
		for method, operation := range methods {
			key := strings.ToUpper(method) + " " + route
			documented[key] = true
			if operation.OperationID == "" {
				t.Errorf("%s has no operationId", key)
			}
			if operationIDs[operation.OperationID] {
				t.Errorf("operationId %q is used twice", operation.OperationID)
			}
			operationIDs[operation.OperationID] = true
			if operation.Summary == "" {
				t.Errorf("%s has no summary", key)
			}
			if len(operation.Responses) == 0 {
				t.Errorf("%s documents no response", key)
			}
		}
	}
	for _, endpoint := range serviceEndpoints {
		if !documented[endpoint] {
			t.Errorf("contract does not document %s", endpoint)
		}
	}
	if len(documented) != len(serviceEndpoints) {
		t.Errorf("contract documents %d routes, want %d: %v", len(documented), len(serviceEndpoints), documented)
	}
}

// The contract is the only description of the API that agents read, so it
// must not leak the platform's internal control plane.
func TestContractExcludesTheInternalControlPlane(t *testing.T) {
	text := string(OpenAPI)
	for _, forbidden := range []string{
		"/internal/",
		"/api/otel",
		"/leases",
		"run_events",
		"worker_token",
	} {
		if strings.Contains(text, forbidden) {
			t.Errorf("contract leaks the internal control plane: %q", forbidden)
		}
	}
}
