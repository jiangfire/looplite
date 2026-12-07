// Package application describes the platform operations that the HTTP and
// MCP exits share.
//
// The catalog is the single list both exits read: the MCP server publishes
// every operation as a tool, and the HTTP server mounts every operation as a
// route. An operation exists here only when its handler exists.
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

// PublicOperations returns the operations both exits expose (规格五). The
// write operations all carry expectedVersion: the compare-and-swap convention
// is how an agent learns that the order changed under its feet.
func PublicOperations() []Operation {
	return []Operation{
		{
			Name: "list_work_orders", Method: "GET", Path: "/api/work-orders", ReadOnly: true,
			Description: "List work orders. Filters: status, projectId, flowTemplateId, assignedToMe, mentionsMe, limit (at most 200; a larger limit is refused with 400), offset. " +
				"total is the full filtered count — not the size of the returned page — and hasMore says whether another page follows (A-PAGE). " +
				"Each order carries mentionsMe and assignedToMe flags for the caller.",
		},
		{
			Name: "get_work_order", Method: "GET", Path: "/api/work-orders/{id}", ReadOnly: true,
			Description: "Read one work order with its discussion thread, timeline, acceptance results, watchers and locked resources.",
		},
		{
			Name: "claim_work_order", Method: "POST", Path: "/api/work-orders/{id}/claim",
			Description: "Claim an open work order. Body: expectedVersion. The answer carries the node snapshot " +
				"(role brief, node-level acceptance conditions, gates, remaining gates) and the resource versions locked at claim time. " +
				"expectedVersion is required: it is the version the order currently holds, and a stale one is refused.",
		},
		{
			Name: "update_work_order", Method: "PATCH", Path: "/api/work-orders/{id}",
			Description: "Update a work order. Body: expectedVersion plus action (start, progress, block, unblock, release, " +
				"comment, output, acceptance) with the fields the action needs: body, comment, mentions, outputs, acceptanceResults. " +
				"Without an action, a human edits title, requirement or acceptance conditions. " +
				"Each action has its own required fields: progress, block and comment need body; " +
				"output needs a non-empty outputs array (one entry per artifact: kind, title, and an optional url); " +
				"acceptance needs a non-empty acceptanceResults array (one entry per acceptance condition).",
		},
		{
			Name: "submit_work_order", Method: "POST", Path: "/api/work-orders/{id}/submit",
			Description: "Submit a work order for the manual gate. Body: expectedVersion and acceptanceResults — " +
				"the agent's self-evaluation of every acceptance condition. " +
				"Both are required: every required acceptance condition needs a verdict before the human judges the order.",
		},
		{
			Name: "list_resources", Method: "GET", Path: "/api/resources", ReadOnly: true,
			Description: "List the resource repository. Filters: type (cli_config, skill, mcp_server), id, version. " +
				"Without filters it returns the current version of every resource.",
		},
		{
			Name: "get_resource", Method: "GET", Path: "/api/resources/{type}/{id}", ReadOnly: true,
			Description: "Read one resource with its content. Query: version to pin a version, otherwise the current one.",
		},
	}
}
