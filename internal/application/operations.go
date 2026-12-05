// Package application describes the platform operations that the HTTP and
// MCP exits share.
//
// A0 keeps only the contract. The operation catalog itself comes back with
// the workflow, work-order and resource-hub domains, so no operation is
// listed here before its handler and its contract exist.
package application

// Operation is one user-facing platform operation, exposed through both the
// HTTP API and the MCP server. Path parameters use the {name} form and are
// supplied separately from query parameters and JSON bodies.
type Operation struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	ReadOnly    bool   `json:"readOnly"`
}

// PublicOperations returns the operations both exits expose.
//
// The catalog is empty during A0: the platform still serves its service-level
// endpoints (health) directly on the HTTP server, and the domain operations
// are published once their handlers exist.
func PublicOperations() []Operation {
	return []Operation{}
}
