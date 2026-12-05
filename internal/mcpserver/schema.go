package mcpserver

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/goccy/go-yaml"

	apidocs "looplite/docs/api"
	"looplite/internal/application"
)

// maxRefDepth bounds how far a chain of contract references is followed.
const maxRefDepth = 12

// httpContract is the OpenAPI document that ships with the platform. It is
// parsed once and then only read.
var httpContract = sync.OnceValue(func() map[string]any {
	parsed := map[string]any{}
	if err := yaml.Unmarshal(apidocs.OpenAPI, &parsed); err != nil {
		return map[string]any{}
	}
	return parsed
})

// ToolInputSchema describes the arguments one operation accepts.
//
// The shape comes from the HTTP contract, so a tool call carries the same
// path parameters, query parameters and body an HTTP caller would send. An
// operation the contract does not document still gets a usable object schema
// built from its path template alone.
func ToolInputSchema(op application.Operation) map[string]any {
	return toolInputSchema(httpContract(), op)
}

// toolInputSchema builds the argument schema of one operation against a given
// contract document.
func toolInputSchema(contract map[string]any, op application.Operation) map[string]any {
	schema := map[string]any{"type": "object", "additionalProperties": false}
	properties := map[string]any{}
	required := []string{}

	if names := pathParameterNames(op.Path); len(names) > 0 {
		fields := map[string]any{}
		for _, name := range names {
			fields[name] = map[string]any{"type": "string", "minLength": 1}
		}
		properties["path"] = map[string]any{
			"type":                 "object",
			"properties":           fields,
			"required":             names,
			"additionalProperties": false,
		}
		required = append(required, "path")
	}

	query := map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}}
	route, method := contractOperation(contract, op)
	queryFields, queryRequired := queryParameterSchema(contract, route, method)
	if len(queryFields) > 0 {
		query["properties"] = queryFields
	}
	if len(queryRequired) > 0 {
		query["required"] = queryRequired
		required = append(required, "query")
	}
	properties["query"] = query

	if op.Method == "POST" || op.Method == "PUT" || op.Method == "PATCH" {
		properties["body"] = requestBodySchema(contract, method)
		if bodyRequired(contract, method) {
			required = append(required, "body")
		}
	}

	schema["properties"] = properties
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

// contractOperation finds the contract route and method object of an
// operation.
//
// The contract and the operation manifest do not always name a path
// parameter the same way, so both paths are compared with their parameter
// names erased.
func contractOperation(contract map[string]any, op application.Operation) (route, method map[string]any) {
	for path, value := range contractObject(contract["paths"]) {
		if contractPathKey(path) != contractPathKey(op.Path) {
			continue
		}
		route = contractObject(value)
		method = contractObject(route[strings.ToLower(op.Method)])
		break
	}
	return route, method
}

// contractPathKey erases the names of the path parameters of a path, so that
// /api/issues/{issueId} and /api/issues/{id} compare equal.
func contractPathKey(path string) string {
	segments := strings.Split(path, "/")
	for index, segment := range segments {
		if strings.HasPrefix(segment, "{") {
			segments[index] = "{}"
		}
	}
	return strings.Join(segments, "/")
}

// queryParameterSchema collects the documented query parameters of a route.
// Parameters declared on the route and on the method are both taken.
func queryParameterSchema(contract map[string]any, route, method map[string]any) (fields map[string]any, required []string) {
	fields = map[string]any{}
	required = []string{}
	routeParameters, _ := route["parameters"].([]any)
	methodParameters, _ := method["parameters"].([]any)
	for _, raw := range append(routeParameters, methodParameters...) {
		parameter := contractObject(resolveRefs(contract, raw, 0))
		if parameter["in"] != "query" {
			continue
		}
		name, _ := parameter["name"].(string)
		if name == "" {
			continue
		}
		field := map[string]any{"type": "string"}
		if description, ok := parameter["description"].(string); ok {
			field["description"] = description
		}
		fields[name] = field
		if needed, _ := parameter["required"].(bool); needed {
			required = append(required, name)
		}
	}
	return fields, required
}

// requestBodySchema returns the documented body schema of a method, or a
// placeholder when the contract does not describe one.
func requestBodySchema(contract map[string]any, method map[string]any) map[string]any {
	body := contractObject(resolveRefs(contract, method["requestBody"], 0))
	content := contractObject(body["content"])
	jsonBody := contractObject(content["application/json"])
	if definition := contractObject(jsonBody["schema"]); len(definition) > 0 {
		return definition
	}
	return map[string]any{"description": "JSON request body; the endpoint contract lists the accepted fields"}
}

// bodyRequired reports whether the contract marks the request body as
// mandatory.
func bodyRequired(contract map[string]any, method map[string]any) bool {
	body := contractObject(resolveRefs(contract, method["requestBody"], 0))
	needed, _ := body["required"].(bool)
	return needed
}

// resolveRefs replaces every local contract reference by the document it
// points at, so a schema can be read without chasing references.
func resolveRefs(contract map[string]any, value any, depth int) any {
	if depth > maxRefDepth {
		return map[string]any{}
	}
	switch node := value.(type) {
	case map[string]any:
		if reference, ok := node["$ref"].(string); ok && strings.HasPrefix(reference, "#/") {
			return resolveRefs(contract, dereference(contract, reference), depth+1)
		}
		resolved := make(map[string]any, len(node))
		for key, item := range node {
			resolved[key] = resolveRefs(contract, item, depth)
		}
		return resolved
	case []any:
		resolved := make([]any, len(node))
		for index, item := range node {
			resolved[index] = resolveRefs(contract, item, depth)
		}
		return resolved
	default:
		return value
	}
}

// dereference walks a local contract reference to the node it names.
func dereference(contract map[string]any, reference string) any {
	target := any(contract)
	for _, key := range strings.Split(strings.TrimPrefix(reference, "#/"), "/") {
		target = contractObject(target)[key]
	}
	return target
}

// contractObject reads a contract node as an object. Nodes of another shape
// read as an empty object.
func contractObject(value any) map[string]any {
	object, _ := value.(map[string]any)
	return object
}

// ValidateToolInput rejects a tool call whose arguments do not match the
// documented shape of the operation.
func ValidateToolInput(op application.Operation, input map[string]any) error {
	return validateValue(ToolInputSchema(op), input, "arguments")
}

// validateValue checks one value against one schema node.
func validateValue(schema map[string]any, value any, path string) error {
	if err := validateComposition(schema, value, path); err != nil {
		return err
	}
	if err := validateType(schema, value, path); err != nil {
		return err
	}
	if err := validateEnum(schema, value, path); err != nil {
		return err
	}
	return validateExtraKeys(schema, value, path)
}

// validateComposition checks the allOf, anyOf and oneOf branches of a schema.
// An allOf branch must all hold, an anyOf branch needs one match and a oneOf
// branch needs exactly one.
func validateComposition(schema map[string]any, value any, path string) error {
	for _, kind := range []string{"allOf", "anyOf", "oneOf"} {
		branches, _ := schema[kind].([]any)
		if len(branches) == 0 {
			continue
		}
		matched := 0
		for _, branch := range branches {
			err := validateValue(contractObject(branch), value, path)
			if err == nil {
				matched++
				continue
			}
			if kind == "allOf" {
				return err
			}
		}
		if kind == "oneOf" && matched != 1 {
			return fmt.Errorf("%s must satisfy one of the documented input shapes", path)
		}
		if kind == "anyOf" && matched == 0 {
			return fmt.Errorf("%s must satisfy one of the documented input shapes", path)
		}
	}
	return nil
}

// validateType checks the value against the type of the schema node.
func validateType(schema map[string]any, value any, path string) error {
	kind := schemaType(schema)
	switch kind {
	case "object":
		fields, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("%s must be an object", path)
		}
		for _, name := range requiredNames(schema) {
			if !hasValue(fields[name]) {
				return fmt.Errorf("%s.%s is required", path, name)
			}
		}
		for name, definition := range contractObject(schema["properties"]) {
			given, ok := fields[name]
			if !ok || given == nil {
				continue
			}
			if err := validateValue(contractObject(definition), given, path+"."+name); err != nil {
				return err
			}
		}
	case "array":
		items, ok := value.([]any)
		if !ok {
			return fmt.Errorf("%s must be an array", path)
		}
		for index, item := range items {
			if err := validateValue(contractObject(schema["items"]), item, fmt.Sprintf("%s[%d]", path, index)); err != nil {
				return err
			}
		}
	case "string":
		if _, ok := value.(string); !ok {
			return fmt.Errorf("%s must be a string", path)
		}
	case "integer", "number":
		number, ok := numericValue(value)
		if !ok {
			return fmt.Errorf("%s must be numeric", path)
		}
		if kind == "integer" && number != math.Trunc(number) {
			return fmt.Errorf("%s must be an integer", path)
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("%s must be a boolean", path)
		}
	}
	return nil
}

// schemaType returns the type of a schema node. A node that carries object
// members but no explicit type is an object.
func schemaType(schema map[string]any) string {
	if declared, ok := schema["type"].(string); ok && declared != "" {
		return declared
	}
	if schema["required"] != nil || schema["properties"] != nil {
		return "object"
	}
	return ""
}

// requiredNames returns the required member names of an object schema.
func requiredNames(schema map[string]any) []string {
	var names []string
	switch declared := schema["required"].(type) {
	case []string:
		names = append(names, declared...)
	case []any:
		for _, name := range declared {
			if text, ok := name.(string); ok {
				names = append(names, text)
			}
		}
	}
	return names
}

// hasValue reports whether a member carries a usable value. A missing
// member, a null and a blank string are all treated as absent.
func hasValue(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(typed) != ""
	default:
		return true
	}
}

// numericValue reads a number from a decoded JSON value.
func numericValue(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case json.Number:
		parsed, err := typed.Float64()
		if err != nil {
			return 0, false
		}
		return parsed, true
	default:
		return 0, false
	}
}

// validateEnum checks that a value is one of the documented choices.
func validateEnum(schema map[string]any, value any, path string) error {
	allowed, ok := schema["enum"].([]any)
	if !ok {
		return nil
	}
	given, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	for _, candidate := range allowed {
		encoded, err := json.Marshal(candidate)
		if err == nil && string(encoded) == string(given) {
			return nil
		}
	}
	return fmt.Errorf("%s has an undocumented value", path)
}

// validateExtraKeys rejects members that the schema does not document.
//
// Only a schema that names additionalProperties as a boolean can forbid extra
// members; a schema that describes them leaves them open.
func validateExtraKeys(schema map[string]any, value any, path string) error {
	allowsExtra, ok := schema["additionalProperties"].(bool)
	if !ok || allowsExtra {
		return nil
	}
	fields, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	documented := contractObject(schema["properties"])
	for key := range fields {
		if _, known := documented[key]; !known {
			return fmt.Errorf("%s.%s is not a documented parameter; put HTTP payload fields in body", path, key)
		}
	}
	return nil
}
