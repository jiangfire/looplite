// Package apidocs holds the public API contract of LoopLite.
//
// The contract is embedded so that the MCP exit and the HTTP server always
// describe the same API, without reading a file from disk.
package apidocs

import _ "embed"

// ContentType is the media type of the contract document.
const ContentType = "application/yaml; charset=utf-8"

// OpenAPI is the public OpenAPI 3.1 contract of the platform.
//
//go:embed openapi.yaml
var OpenAPI []byte

// Contract returns the contract document as a string.
func Contract() string { return string(OpenAPI) }
