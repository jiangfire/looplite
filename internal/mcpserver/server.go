package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strings"

	"looplite/internal/application"
)

const (
	serverName    = "looplite-platform"
	serverVersion = "1.0.0"
)

// ToolInput holds the arguments of one operation call, split the same way an
// HTTP caller would split them: path parameters, query parameters and a JSON
// body.
type ToolInput struct {
	Path  map[string]string `json:"path,omitempty"`
	Query map[string]string `json:"query,omitempty"`
	Body  any               `json:"body,omitempty"`
}

// InvokeResult is the HTTP-shaped answer of one operation call.
type InvokeResult struct {
	Status      int
	ContentType string
	Body        []byte
}

// Invoker performs one operation call on behalf of the MCP server.
type Invoker interface {
	Invoke(context.Context, application.Operation, ToolInput) (InvokeResult, error)
}

// LocalInvoker runs the operation against the platform HTTP handler that is
// already mounted in this process.
type LocalInvoker struct {
	Handler http.Handler
}

// Invoke calls the operation through the in-process HTTP handler.
func (i LocalInvoker) Invoke(ctx context.Context, op application.Operation, input ToolInput) (InvokeResult, error) {
	if i.Handler == nil {
		return InvokeResult{}, errors.New("platform API handler is unavailable")
	}
	if strings.TrimSpace(op.Path) == "" {
		return InvokeResult{}, fmt.Errorf("operation %q has no path", op.Name)
	}
	target, err := operationTarget(op.Path, input)
	if err != nil {
		return InvokeResult{}, err
	}
	payload, err := encodeBody(input.Body)
	if err != nil {
		return InvokeResult{}, err
	}
	req := httptest.NewRequest(op.Method, target, payload).WithContext(ctx)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	forwardCredentials(req, ctx)
	recorder := httptest.NewRecorder()
	i.Handler.ServeHTTP(recorder, req)
	resp := recorder.Result()
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return InvokeResult{}, err
	}
	return InvokeResult{
		Status:      resp.StatusCode,
		ContentType: resp.Header.Get("Content-Type"),
		Body:        raw,
	}, nil
}

// RemoteInvoker runs the operation against a platform HTTP API reached over
// the network.
type RemoteInvoker struct {
	BaseURL  string
	Username string
	Password string
	Token    string
	Client   *http.Client
}

// Invoke calls the operation against the remote platform API.
func (i RemoteInvoker) Invoke(ctx context.Context, op application.Operation, input ToolInput) (InvokeResult, error) {
	base := strings.TrimRight(strings.TrimSpace(i.BaseURL), "/")
	if base == "" {
		return InvokeResult{}, errors.New("LOOPLITE_API_URL is required")
	}
	target, err := operationTarget(op.Path, input)
	if err != nil {
		return InvokeResult{}, err
	}
	payload, err := encodeBody(input.Body)
	if err != nil {
		return InvokeResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, op.Method, base+target, payload)
	if err != nil {
		return InvokeResult{}, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	switch {
	case strings.TrimSpace(i.Token) != "":
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(i.Token))
	case i.Username != "" || i.Password != "":
		req.SetBasicAuth(i.Username, i.Password)
	}
	client := i.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return InvokeResult{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return InvokeResult{}, err
	}
	return InvokeResult{
		Status:      resp.StatusCode,
		ContentType: resp.Header.Get("Content-Type"),
		Body:        raw,
	}, nil
}

// callerCredentials carries the browser session of the caller of the MCP
// endpoint onto the synthetic API calls a LocalInvoker makes. Without it a
// login-gated endpoint would see an anonymous request even though the user is
// signed in.
type callerCredentials struct {
	cookie string
	bearer string
}

// credentialsKey is the context key the caller credentials travel under.
type credentialsKey struct{}

// withCallerCredentials stores the credentials of an inbound MCP request in
// the context.
func withCallerCredentials(ctx context.Context, r *http.Request) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if r == nil {
		return ctx
	}
	cookie := strings.TrimSpace(r.Header.Get("Cookie"))
	bearer := strings.TrimSpace(r.Header.Get("Authorization"))
	if cookie == "" && bearer == "" {
		return ctx
	}
	return context.WithValue(ctx, credentialsKey{}, callerCredentials{
		cookie: cookie,
		bearer: bearer,
	})
}

// forwardCredentials copies the caller credentials onto an outbound request,
// leaving headers that are already set alone.
func forwardCredentials(req *http.Request, ctx context.Context) {
	if req == nil || ctx == nil {
		return
	}
	credentials, ok := ctx.Value(credentialsKey{}).(callerCredentials)
	if !ok {
		return
	}
	if credentials.cookie != "" && req.Header.Get("Cookie") == "" {
		req.Header.Set("Cookie", credentials.cookie)
	}
	if credentials.bearer != "" && req.Header.Get("Authorization") == "" {
		req.Header.Set("Authorization", credentials.bearer)
	}
}

// Server exposes the platform operation catalog as an MCP server.
type Server struct {
	invoker    Invoker
	operations map[string]application.Operation
}

// New builds a server over the operations the platform publishes.
func New(invoker Invoker) *Server {
	catalog := make(map[string]application.Operation)
	for _, op := range application.PublicOperations() {
		catalog[op.Name] = op
	}
	return &Server{invoker: invoker, operations: catalog}
}

// HTTPHandler returns the Streamable HTTP endpoint of the server.
func (s *Server) HTTPHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
			return
		case http.MethodPost:
		default:
			w.Header().Set("Allow", "POST, DELETE")
			if r.Method == http.MethodGet {
				writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
					"error": "stateless Streamable HTTP accepts JSON-RPC POST requests",
				})
				return
			}
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var request rpcRequest
		decoder := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
		decoder.UseNumber()
		if err := decoder.Decode(&request); err != nil {
			writeJSON(w, http.StatusBadRequest, rpcFailure(nil, -32700, "parse error", err.Error()))
			return
		}
		response := s.dispatch(withCallerCredentials(r.Context(), r), request)
		if response == nil {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("MCP-Protocol-Version", negotiatedProtocol(request))
		writeJSON(w, http.StatusOK, response)
	})
}

// ServeStdio runs the server over newline-delimited JSON-RPC on the given
// streams, which is how an MCP client starts the platform as a subprocess.
func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 4<<20)
	encoder := json.NewEncoder(out)
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		var request rpcRequest
		if err := json.Unmarshal(scanner.Bytes(), &request); err != nil {
			if err := encoder.Encode(rpcFailure(nil, -32700, "parse error", err.Error())); err != nil {
				return err
			}
			continue
		}
		response := s.dispatch(ctx, request)
		if response == nil {
			continue
		}
		if err := encoder.Encode(response); err != nil {
			return err
		}
	}
	return scanner.Err()
}

// ServeRemoteStdio runs the server over stdio against a remote platform API.
// The connection details come from the environment.
func ServeRemoteStdio(ctx context.Context) error {
	invoker := RemoteInvoker{
		BaseURL:  os.Getenv("LOOPLITE_API_URL"),
		Username: os.Getenv("LOOPLITE_API_USER"),
		Password: os.Getenv("LOOPLITE_API_PASS"),
		Token:    os.Getenv("LOOPLITE_API_TOKEN"),
	}
	return New(invoker).ServeStdio(ctx, os.Stdin, os.Stdout)
}

// rpcRequest is one inbound JSON-RPC message.
type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// rpcResponse is one outbound JSON-RPC message.
type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

// rpcError is the error member of a JSON-RPC message.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// dispatch answers one JSON-RPC request. A nil answer means the request was a
// notification and needs no reply.
func (s *Server) dispatch(ctx context.Context, request rpcRequest) *rpcResponse {
	if strings.HasPrefix(request.Method, "notifications/") {
		return nil
	}
	switch request.Method {
	case "initialize":
		return &rpcResponse{JSONRPC: "2.0", ID: request.ID, Result: map[string]any{
			"protocolVersion": negotiatedProtocol(request),
			"capabilities": map[string]any{
				"tools":     map[string]any{"listChanged": false},
				"resources": map[string]any{"subscribe": false, "listChanged": false},
			},
			"serverInfo":   map[string]string{"name": serverName, "version": serverVersion},
			"instructions": "LoopLite platform operations. A mutating tool changes platform state; a read-only tool only inspects it.",
		}}
	case "ping":
		return &rpcResponse{JSONRPC: "2.0", ID: request.ID, Result: map[string]any{}}
	case "tools/list":
		return &rpcResponse{JSONRPC: "2.0", ID: request.ID, Result: map[string]any{"tools": s.toolCatalog()}}
	case "tools/call":
		result, err := s.callTool(ctx, request.Params)
		if err != nil {
			return rpcFailure(request.ID, -32602, "invalid tool call", err.Error())
		}
		return &rpcResponse{JSONRPC: "2.0", ID: request.ID, Result: result}
	case "resources/list":
		return &rpcResponse{JSONRPC: "2.0", ID: request.ID, Result: map[string]any{"resources": []any{}}}
	case "resources/templates/list":
		return &rpcResponse{JSONRPC: "2.0", ID: request.ID, Result: map[string]any{"resourceTemplates": resourceTemplates()}}
	case "resources/read":
		result, err := s.readResource(ctx, request.Params)
		if err != nil {
			return rpcFailure(request.ID, -32602, "resource read failed", err.Error())
		}
		return &rpcResponse{JSONRPC: "2.0", ID: request.ID, Result: result}
	default:
		return rpcFailure(request.ID, -32601, "method not found", request.Method)
	}
}

// negotiatedProtocol picks the protocol revision to answer with. An unknown
// revision falls back to the newest one the server speaks.
func negotiatedProtocol(request rpcRequest) string {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(request.Params, &params)
	switch params.ProtocolVersion {
	case "2024-11-05", "2025-03-26", "2025-06-18":
		return params.ProtocolVersion
	default:
		return "2025-06-18"
	}
}

// toolCatalog lists the tools of the published operations, sorted by name.
func (s *Server) toolCatalog() []map[string]any {
	names := make([]string, 0, len(s.operations))
	for name := range s.operations {
		names = append(names, name)
	}
	sort.Strings(names)
	catalog := make([]map[string]any, 0, len(names))
	for _, name := range names {
		op := s.operations[name]
		catalog = append(catalog, map[string]any{
			"name":        op.Name,
			"description": op.Description + " (" + op.Method + " " + op.Path + ")",
			"inputSchema": ToolInputSchema(op),
			"annotations": map[string]any{
				"readOnlyHint":    op.ReadOnly,
				"destructiveHint": !op.ReadOnly && destructiveOperation(op),
				"idempotentHint":  op.ReadOnly || op.Method == "PUT" || op.Method == "DELETE",
			},
		})
	}
	return catalog
}

// destructiveOperation reports whether an operation should be marked as
// destructive for the client.
func destructiveOperation(op application.Operation) bool {
	if op.Method == "DELETE" {
		return true
	}
	return strings.Contains(op.Name, "reject") || strings.Contains(op.Name, "cancel")
}

// callTool runs one tool call and renders the answer as MCP tool content.
func (s *Server) callTool(ctx context.Context, raw json.RawMessage) (map[string]any, error) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, err
	}
	op, known := s.operations[params.Name]
	if !known {
		return nil, fmt.Errorf("unknown tool %q", params.Name)
	}
	arguments := map[string]any{}
	if len(params.Arguments) > 0 && string(params.Arguments) != "null" {
		if err := json.Unmarshal(params.Arguments, &arguments); err != nil {
			return toolError("arguments must be an object", 400), nil
		}
	}
	if err := ValidateToolInput(op, arguments); err != nil {
		return toolError(err.Error(), 400), nil
	}
	var input ToolInput
	if len(params.Arguments) > 0 && string(params.Arguments) != "null" {
		decoder := json.NewDecoder(bytes.NewReader(params.Arguments))
		decoder.UseNumber()
		if err := decoder.Decode(&input); err != nil {
			return nil, err
		}
	}
	result, err := s.invoker.Invoke(ctx, op, input)
	if err != nil {
		return toolError(err.Error(), 0), nil
	}
	return toolContent(result), nil
}

// toolContent renders an operation answer as MCP tool content.
func toolContent(result InvokeResult) map[string]any {
	text := string(result.Body)
	if text == "" {
		text = http.StatusText(result.Status)
	} else if !strings.HasSuffix(text, "\n") {
		// The JSON encoder of the API handler writes a trailing newline that
		// the compact encoder of the MCP tool content does not.
		text += "\n"
	}
	content := map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": result.Status < 200 || result.Status >= 300,
	}
	var decoded any
	if json.Unmarshal(result.Body, &decoded) == nil {
		content["structuredContent"] = map[string]any{"status": result.Status, "data": decoded}
	}
	return content
}

// toolError renders a failure as MCP tool content.
func toolError(message string, status int) map[string]any {
	data := map[string]any{"error": message}
	if status != 0 {
		data["status"] = status
	}
	raw, _ := json.Marshal(data)
	return map[string]any{
		"content":           []map[string]any{{"type": "text", "text": string(raw)}},
		"structuredContent": data,
		"isError":           true,
	}
}

// resourceRoute binds one MCP resource URI to the operation that serves it.
type resourceRoute struct {
	template  string
	name      string
	summary   string
	mimeType  string
	operation string
	// parameters reads the path parameters of the operation out of the
	// segments of the URI. It reports whether the segments fit the route.
	parameters func(segments []string, input *ToolInput) bool
}

// resourceRoutes are the resource routes the platform knows about.
var resourceRoutes = []resourceRoute{
	{
		template:  "looplite://runs/{id}/artifacts/{artifactId}",
		name:      "Run artifact",
		summary:   "An artifact captured from a run",
		mimeType:  "text/markdown",
		operation: "runs_artifact_get",
		parameters: func(segments []string, input *ToolInput) bool {
			if len(segments) != 3 || segments[1] != "artifacts" {
				return false
			}
			input.Path["id"] = segments[0]
			input.Path["artifactId"] = segments[2]
			return true
		},
	},
	{
		template:  "looplite://runs/{id}/logs",
		name:      "Run worker logs",
		summary:   "The complete worker log of a run",
		mimeType:  "text/plain",
		operation: "runs_logs_download",
		parameters: func(segments []string, input *ToolInput) bool {
			if len(segments) != 2 || segments[1] != "logs" {
				return false
			}
			input.Path["id"] = segments[0]
			return true
		},
	},
}

// resourceTemplates lists the resource templates the platform serves.
func resourceTemplates() []map[string]any {
	templates := make([]map[string]any, 0, len(resourceRoutes))
	for _, route := range resourceRoutes {
		templates = append(templates, map[string]any{
			"uriTemplate": route.template,
			"name":        route.name,
			"description": route.summary,
			"mimeType":    route.mimeType,
		})
	}
	return templates
}

// readResource answers a resource read request.
//
// The operation behind the URI has to be published. A resource of a domain
// the platform does not serve yet is reported as unavailable instead of
// reaching the API with an empty path.
func (s *Server) readResource(ctx context.Context, raw json.RawMessage) (map[string]any, error) {
	var params struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(raw, &params); err != nil {
		return nil, err
	}
	parsed, err := url.Parse(params.URI)
	if err != nil || parsed.Scheme != "looplite" || parsed.Host != "runs" {
		return nil, errors.New("unsupported resource URI")
	}
	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	for _, route := range resourceRoutes {
		input := ToolInput{Path: map[string]string{}}
		if !route.parameters(segments, &input) {
			continue
		}
		op, published := s.operations[route.operation]
		if !published {
			return nil, fmt.Errorf("resource %q is not published", params.URI)
		}
		result, err := s.invoker.Invoke(ctx, op, input)
		if err != nil {
			return nil, err
		}
		if result.Status < 200 || result.Status >= 300 {
			return nil, fmt.Errorf("platform API returned %d: %s", result.Status, strings.TrimSpace(string(result.Body)))
		}
		mime := strings.TrimSpace(strings.Split(result.ContentType, ";")[0])
		if mime == "" {
			mime = route.mimeType
		}
		return map[string]any{
			"contents": []map[string]any{{
				"uri":      params.URI,
				"mimeType": mime,
				"text":     string(result.Body),
			}},
		}, nil
	}
	return nil, errors.New("unsupported resource URI")
}

// operationTarget renders the path and query of an operation call.
func operationTarget(pathTemplate string, input ToolInput) (string, error) {
	target := pathTemplate
	for _, name := range pathParameterNames(pathTemplate) {
		value := strings.TrimSpace(input.Path[name])
		if value == "" {
			return "", fmt.Errorf("path.%s is required", name)
		}
		target = strings.ReplaceAll(target, "{"+name+"}", url.PathEscape(value))
	}
	if len(input.Query) == 0 {
		return target, nil
	}
	query := url.Values{}
	for key, value := range input.Query {
		query.Set(key, value)
	}
	return target + "?" + query.Encode(), nil
}

// pathParameterNames returns the names of the path parameters of a path
// template.
func pathParameterNames(path string) []string {
	var names []string
	for {
		start := strings.IndexByte(path, '{')
		if start < 0 {
			break
		}
		end := strings.IndexByte(path[start+1:], '}')
		if end < 0 {
			break
		}
		name := path[start+1 : start+1+end]
		if name != "" {
			names = append(names, name)
		}
		path = path[start+end+2:]
	}
	return names
}

// encodeBody renders a request body as a reader.
func encodeBody(value any) (io.Reader, error) {
	if value == nil {
		return nil, nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(raw), nil
}

// rpcFailure builds a JSON-RPC error answer.
func rpcFailure(id any, code int, message string, data any) *rpcResponse {
	return &rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &rpcError{Code: code, Message: message, Data: data},
	}
}

// writeJSON writes one JSON answer.
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
