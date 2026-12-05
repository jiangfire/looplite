package domain

import "time"

// Resource types of the resource repository. The platform stores all three as
// opaque content and never installs or runs them.
const (
	ResourceTypeCLIConfig = "cli_config"
	ResourceTypeSkill     = "skill"
	ResourceTypeMCPServer = "mcp_server"
)

// ResourceRef points at one version of a resource.
type ResourceRef struct {
	Type    string `json:"type"` // cli_config | skill | mcp_server
	ID      string `json:"id"`
	Version int    `json:"version"`
}

// ResourceVersion is one published version of a resource.
type ResourceVersion struct {
	Type    string `json:"type"`
	ID      string `json:"id"`
	Version int    `json:"version"`
	// Current marks the version a new work order is bound to.
	Current     bool      `json:"current"`
	PublishedAt time.Time `json:"publishedAt"`
	// Content holds the resource itself: a configuration fragment for
	// cli_config, a file tree for skill, a service definition for mcp_server.
	Content any `json:"content,omitempty"`
	// ProbeResult is only set for mcp_server: the outcome of probing the
	// service definition with the MCP client.
	ProbeResult *MCPProbeResult `json:"probeResult,omitempty"`
}

// MCPProbeResult is the outcome of probing an MCP service definition.
type MCPProbeResult struct {
	OK        bool      `json:"ok"`
	Detail    string    `json:"detail,omitempty"`
	ToolCount int       `json:"toolCount,omitempty"`
	ProbedAt  time.Time `json:"probedAt,omitempty"`
}
