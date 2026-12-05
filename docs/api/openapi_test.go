package apidocs

import (
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

// serviceEndpoints are the service-level endpoints the skeleton serves. The
// domain endpoints are added to the contract when their handlers exist.
var serviceEndpoints = []string{
	"GET /api/health",
	"GET /api/openapi.yaml",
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
