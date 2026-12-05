// Package mcpclient speaks the Model Context Protocol to a remote MCP server.
//
// The platform keeps this client for one job: proving that a stored MCP server
// definition actually answers. Definitions live in the resource repository as
// plain data; this package turns one of them into a verified endpoint without
// installing or launching anything.
//
// The transport is Streamable HTTP. Every JSON-RPC call is a POST to the
// server endpoint. The server may answer with a JSON body or with a
// server-sent event stream; both are understood.
//
// One client owns one MCP session. The session opens lazily with the first
// call, carries the session identifier the server may hand out, and is
// renegotiated on its own when the server reports that it forgot the session.
package mcpclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	// payloadCeiling caps how many bytes of a server reply are read.
	payloadCeiling = 16 << 20
	// redirectCeiling caps how many redirects the HTTP client follows.
	redirectCeiling = 5
	// failureBodyCeiling caps how much of a failing reply is kept for the error.
	failureBodyCeiling = 8 << 10
	// defaultTimeout bounds one complete request when the caller sets none.
	defaultTimeout = 60 * time.Second
)

// clientName identifies this client to the remote server.
const (
	clientName    = "looplite"
	clientVersion = "1.0.0"
)

// protocolVersions are the MCP revisions this client offers, newest first. A
// server that rejects the newest one is asked again with the older one.
var protocolVersions = []string{"2025-06-18", "2024-11-05"}

// HTTPError reports a transport failure: the server answered with a status
// code outside the 2xx range.
//
// The authentication challenge is kept so a caller can start an OAuth
// discovery flow, and credential-looking fragments of the body are redacted by
// Error.
type HTTPError struct {
	StatusCode      int
	WWWAuthenticate string
	RetryAfter      string
	Body            string
}

// RPCError reports a protocol failure: the JSON-RPC envelope carried an error
// member instead of a result.
type RPCError struct {
	Code    int
	Message string
	Label   string
}

// Error renders the remote error code together with the label of the call
// that produced it.
func (e *RPCError) Error() string {
	return fmt.Sprintf("mcp %s error [%d]: %s", e.Label, e.Code, e.Message)
}

// Error renders the HTTP status and, when the server sent one, a redacted
// excerpt of the reply body.
func (e *HTTPError) Error() string {
	body := strings.TrimSpace(e.Body)
	if body == "" {
		return fmt.Sprintf("gateway HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("gateway HTTP %d: %s", e.StatusCode, scrubSecrets(body))
}

var (
	bearerPattern      = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]+`)
	secretFieldPattern = regexp.MustCompile(`(?i)("?(?:access_token|refresh_token|id_token|client_secret)"?\s*[:=]\s*"?)([^"&\s,}]+)`)
)

// scrubSecrets removes credential-looking fragments from a reply body and
// keeps the excerpt short enough to log.
func scrubSecrets(body string) string {
	body = bearerPattern.ReplaceAllString(body, "Bearer ***")
	body = secretFieldPattern.ReplaceAllString(body, "${1}***")
	return clipRunes(body, 512)
}

// clipRunes shortens text to at most limit runes.
func clipRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}

// Client talks MCP to one remote server.
//
// A client is safe for concurrent use: calls may overlap, but only one
// handshake runs at a time.
type Client struct {
	endpoint string
	headers  map[string]string
	http     *http.Client

	mu         sync.Mutex
	seq        int64
	negotiated bool
	session    string
	epoch      uint64

	handshake sync.Mutex
}

// New builds a client for the given endpoint.
//
// The endpoint is normalised so that a trailing slash on the path does not
// change the identity of the endpoint, while a query string does.
func New(url string, headers map[string]string) *Client {
	return &Client{
		endpoint: canonicalEndpoint(url),
		headers:  headers,
		http: &http.Client{
			Transport:     newGuardedTransport(),
			Timeout:       defaultTimeout,
			CheckRedirect: refuseForeignRedirect,
		},
	}
}

// canonicalEndpoint trims a trailing slash from the path of an endpoint. The
// query string is part of the endpoint identity and is kept as it is.
func canonicalEndpoint(raw string) string {
	raw = strings.TrimSpace(raw)
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return strings.TrimRight(raw, "/")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.Fragment = ""
	parsed.User = nil
	return parsed.String()
}

// refuseForeignRedirect follows redirects that stay on the origin of the
// first request, and stops after redirectCeiling hops.
func refuseForeignRedirect(req *http.Request, via []*http.Request) error {
	if len(via) == 0 {
		return nil
	}
	if len(via) > redirectCeiling {
		return fmt.Errorf("mcp redirect limit (%d) exceeded", redirectCeiling)
	}
	origin := via[0].URL
	if origin == nil ||
		!strings.EqualFold(req.URL.Scheme, origin.Scheme) ||
		!strings.EqualFold(req.URL.Host, origin.Host) {
		return errors.New("mcp refuses cross-origin redirect")
	}
	return nil
}

// WithTransport installs a custom HTTP round tripper and returns the client.
func (c *Client) WithTransport(rt http.RoundTripper) *Client {
	if c != nil && rt != nil {
		c.http.Transport = rt
	}
	return c
}

// WithTimeout bounds one complete request and returns the client. A timeout
// of zero or less leaves the current bound alone.
func (c *Client) WithTimeout(timeout time.Duration) *Client {
	if c != nil && timeout > 0 {
		c.http.Timeout = timeout
	}
	return c
}

// SetHeaders replaces the request headers, for example after a token refresh.
func (c *Client) SetHeaders(headers map[string]string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.headers = headers
	c.mu.Unlock()
}

// Header returns one request header. The name is matched without regard to
// case.
func (c *Client) Header(key string) string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for name, value := range c.headers {
		if strings.EqualFold(name, key) {
			return value
		}
	}
	return ""
}

// HeaderSnapshot returns a copy of the current request headers.
func (c *Client) HeaderSnapshot() map[string]string {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return copyHeaders(c.headers)
}

// Clone returns an independent client for the same endpoint. The clone starts
// without a session and shares no header map with the original.
func (c *Client) Clone(timeout time.Duration) *Client {
	if c == nil {
		return nil
	}
	clone := New(c.endpoint, c.HeaderSnapshot())
	if rt := c.roundTripper(); rt != nil {
		clone.WithTransport(rt)
	}
	return clone.WithTimeout(timeout)
}

// roundTripper returns the HTTP transport in use.
func (c *Client) roundTripper() http.RoundTripper {
	if c == nil || c.http == nil {
		return nil
	}
	return c.http.Transport
}

// copyHeaders duplicates a header map.
func copyHeaders(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for name, value := range in {
		out[name] = value
	}
	return out
}

// Tool is one entry of the remote server's tool catalog.
type Tool struct {
	Name         string          `json:"name"`
	Description  string          `json:"description,omitempty"`
	InputSchema  json.RawMessage `json:"inputSchema,omitempty"`
	OutputSchema json.RawMessage `json:"outputSchema,omitempty"`
	Annotations  json.RawMessage `json:"annotations,omitempty"`
}

// rpcRequest is one outgoing JSON-RPC call.
type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// rpcEnvelope is the reply shape shared by every JSON-RPC answer.
type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcFault       `json:"error,omitempty"`
}

// rpcFault is the error member of a JSON-RPC reply.
type rpcFault struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// toolOutcome is the result member of a tools/call reply.
type toolOutcome struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	IsError           bool            `json:"isError,omitempty"`
}

// toolCatalog is the result member of a tools/list reply.
type toolCatalog struct {
	Tools []Tool `json:"tools"`
}

// ListTools returns the remote tool catalog.
func (c *Client) ListTools() ([]Tool, error) {
	return c.ListToolsContext(context.Background())
}

// ListToolsContext is ListTools with a caller-supplied deadline.
func (c *Client) ListToolsContext(ctx context.Context) ([]Tool, error) {
	raw, err := c.invoke(ctx, "tools/list", map[string]any{}, "tools/list")
	if err != nil {
		return nil, err
	}
	var catalog toolCatalog
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return nil, fmt.Errorf("mcp tools/list result: %w", err)
	}
	return catalog.Tools, nil
}

// CallTool runs a remote tool and returns its text output.
func (c *Client) CallTool(name string, args map[string]any) (string, error) {
	return c.CallToolContext(context.Background(), name, args)
}

// CallToolContext is CallTool with a caller-supplied deadline.
func (c *Client) CallToolContext(ctx context.Context, name string, args map[string]any) (string, error) {
	text, structured, err := c.CallToolStructuredContext(ctx, name, args)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(text) == "" && len(structured) > 0 && string(structured) != "null" {
		return strings.TrimSpace(string(structured)), nil
	}
	return text, nil
}

// CallToolStructuredContext runs a remote tool and returns both the joined
// text blocks and the structured content of the MCP 2025-06-18 extension.
func (c *Client) CallToolStructuredContext(ctx context.Context, name string, args map[string]any) (string, json.RawMessage, error) {
	params := map[string]any{
		"name":      name,
		"arguments": args,
	}
	raw, err := c.invoke(ctx, "tools/call", params, "tool "+name)
	if err != nil {
		return "", nil, err
	}
	var outcome toolOutcome
	if err := json.Unmarshal(raw, &outcome); err != nil {
		return strings.TrimSpace(string(raw)), nil, nil
	}
	if outcome.IsError {
		if len(outcome.Content) > 0 && strings.TrimSpace(outcome.Content[0].Text) != "" {
			return "", nil, fmt.Errorf("mcp tool %s: %s", name, outcome.Content[0].Text)
		}
		return "", nil, fmt.Errorf("mcp tool %s returned isError", name)
	}
	var blocks []string
	for _, block := range outcome.Content {
		if block.Type == "text" && block.Text != "" {
			blocks = append(blocks, block.Text)
		}
	}
	var structured json.RawMessage
	if trimmed := bytes.TrimSpace(outcome.StructuredContent); len(trimmed) > 0 && string(trimmed) != "null" {
		structured = trimmed
	}
	return strings.Join(blocks, "\n"), structured, nil
}

// invoke performs one JSON-RPC call. It opens the session when needed and, if
// the server reports that the session is gone, renegotiates once and retries
// so a rolling restart of the server does not fail the call.
func (c *Client) invoke(ctx context.Context, method string, params any, label string) (json.RawMessage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for attempt := 0; attempt < 2; attempt++ {
		if err := c.negotiate(ctx); err != nil {
			return nil, fmt.Errorf("mcp init: %w", err)
		}
		session, epoch := c.sessionState()
		raw, err := c.exchange(ctx, method, params, session)
		if err == nil {
			return decodeEnvelope(raw, label)
		}
		if attempt == 0 && session != "" && isSessionGone(err) {
			c.dropSession(session, epoch)
			continue
		}
		return nil, err
	}
	return nil, fmt.Errorf("mcp %s: session retry exhausted", label)
}

// decodeEnvelope unwraps the result member of a JSON-RPC reply.
func decodeEnvelope(raw json.RawMessage, label string) (json.RawMessage, error) {
	var envelope rpcEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("mcp decode %s: %w (body: %s)", label, err, string(raw))
	}
	if envelope.Error != nil {
		return nil, &RPCError{Code: envelope.Error.Code, Message: envelope.Error.Message, Label: label}
	}
	return envelope.Result, nil
}

// exchange posts one JSON-RPC call and returns the raw reply body.
func (c *Client) exchange(ctx context.Context, method string, params any, session string) (json.RawMessage, error) {
	body, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		ID:      c.nextID(),
		Method:  method,
		Params:  params,
	})
	if err != nil {
		return nil, err
	}
	req, err := c.buildRequest(ctx, body, session)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("mcp request %s: %w", method, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, httpFailure(resp)
	}
	payload, err := readPayload(resp)
	if err != nil {
		return nil, fmt.Errorf("mcp response %s: %w", method, err)
	}
	if message, ok := gatewayFault(payload); ok {
		return nil, fmt.Errorf("mcp gateway error: %s", message)
	}
	return payload, nil
}

// httpFailure turns a reply with a non-2xx status into an HTTPError.
func httpFailure(resp *http.Response) *HTTPError {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, failureBodyCeiling))
	return &HTTPError{
		StatusCode:      resp.StatusCode,
		WWWAuthenticate: resp.Header.Get("WWW-Authenticate"),
		RetryAfter:      resp.Header.Get("Retry-After"),
		Body:            strings.TrimSpace(string(raw)),
	}
}

// gatewayFault recognises a reply that is a plain gateway complaint rather
// than a JSON-RPC envelope.
func gatewayFault(payload []byte) (string, bool) {
	var complaint struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(payload, &complaint) != nil || complaint.Error == "" {
		return "", false
	}
	var members map[string]json.RawMessage
	if json.Unmarshal(payload, &members) != nil {
		return "", false
	}
	if _, ok := members["result"]; ok {
		return "", false
	}
	if _, ok := members["id"]; ok {
		return "", false
	}
	return complaint.Error, true
}

// isSessionGone reports whether the server forgot the session.
func isSessionGone(err error) bool {
	var failure *HTTPError
	if !errors.As(err, &failure) {
		return false
	}
	return failure.StatusCode == http.StatusNotFound
}

// buildRequest builds the POST for one call and applies the current headers
// plus the session identifier of the given session.
func (c *Client) buildRequest(ctx context.Context, body []byte, session string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	c.mu.Lock()
	for name, value := range c.headers {
		req.Header.Set(name, value)
	}
	c.mu.Unlock()
	if session != "" {
		req.Header.Set("Mcp-Session-Id", session)
	}
	return req, nil
}

// negotiate opens the MCP session when it is not open yet.
func (c *Client) negotiate(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	open := c.negotiated
	c.mu.Unlock()
	if open {
		return nil
	}

	c.handshake.Lock()
	defer c.handshake.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	open = c.negotiated
	c.mu.Unlock()
	if open {
		return nil
	}

	session, err := c.initialize(ctx)
	if err != nil {
		return err
	}

	c.mu.Lock()
	if session != "" {
		c.session = session
		c.epoch++
	}
	c.negotiated = true
	c.mu.Unlock()

	c.notifyInitialized(ctx, session)
	return ctx.Err()
}

// initialize runs the initialize handshake. It offers the newest protocol
// revision first and falls back to the older one when the server refuses it.
func (c *Client) initialize(ctx context.Context) (string, error) {
	var session string
	for index, version := range protocolVersions {
		body, err := json.Marshal(rpcRequest{
			JSONRPC: "2.0",
			ID:      c.nextID(),
			Method:  "initialize",
			Params: map[string]any{
				"protocolVersion": version,
				"capabilities":    map[string]any{},
				"clientInfo": map[string]any{
					"name":    clientName,
					"version": clientVersion,
				},
			},
		})
		if err != nil {
			return "", err
		}
		req, err := c.buildRequest(ctx, body, "")
		if err != nil {
			return "", err
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return "", err
		}
		// An authentication failure has to reach the caller so an OAuth
		// connector can refresh its token and try again.
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			failure := httpFailure(resp)
			resp.Body.Close()
			return "", failure
		}
		if handed := strings.TrimSpace(resp.Header.Get("Mcp-Session-Id")); handed != "" {
			session = handed
		}
		payload, readErr := readPayload(resp)
		status := resp.StatusCode
		resp.Body.Close()
		if readErr != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			break
		}
		if index == 0 && (status == http.StatusBadRequest || carriesFault(payload)) {
			continue
		}
		break
	}
	return session, nil
}

// notifyInitialized tells the server that the client is ready.
func (c *Client) notifyInitialized(ctx context.Context, session string) {
	body, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		ID:      0,
		Method:  "notifications/initialized",
	})
	if err != nil {
		return
	}
	req, err := c.buildRequest(ctx, body, session)
	if err != nil {
		return
	}
	resp, err := c.http.Do(req)
	if err == nil {
		resp.Body.Close()
	}
}

// carriesFault reports whether a reply body is a JSON-RPC error.
func carriesFault(payload []byte) bool {
	var envelope rpcEnvelope
	if json.Unmarshal(payload, &envelope) != nil {
		return false
	}
	return envelope.Error != nil
}

// nextID hands out the next JSON-RPC request identifier.
func (c *Client) nextID() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	return c.seq
}

// sessionState returns the current session identifier and its epoch.
func (c *Client) sessionState() (string, uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.session, c.epoch
}

// dropSession forgets the session, but only when it is still the session that
// produced the failure. A peer that already renegotiated keeps its session.
func (c *Client) dropSession(session string, epoch uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if session == "" || c.session != session || c.epoch != epoch {
		return false
	}
	c.session = ""
	c.negotiated = false
	c.epoch++
	return true
}

// readPayload reads the body of a reply, following the content type.
func readPayload(resp *http.Response) ([]byte, error) {
	if strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		return readEventStream(io.LimitReader(resp.Body, payloadCeiling))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, payloadCeiling+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > payloadCeiling {
		return nil, fmt.Errorf("mcp response exceeds %d bytes", payloadCeiling)
	}
	return raw, nil
}

// readEventStream pulls one JSON-RPC envelope out of a server-sent event
// stream. Events that carry no envelope, such as progress notifications, are
// skipped.
func readEventStream(reader io.Reader) ([]byte, error) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64<<10), 4<<20)
	var pending []string
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if len(pending) > 0 {
				joined := strings.Join(pending, "\n")
				pending = pending[:0]
				if envelope, ok := envelopeOf(joined); ok {
					return envelope, nil
				}
			}
			continue
		}
		if payload, ok := strings.CutPrefix(line, "data: "); ok {
			pending = append(pending, payload)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("SSE read error: %w", err)
	}
	if len(pending) > 0 {
		return []byte(strings.Join(pending, "\n")), nil
	}
	return nil, fmt.Errorf("no data in SSE stream")
}

// envelopeOf reports whether text is a JSON-RPC answer to a call and returns
// it unchanged when it is.
func envelopeOf(text string) ([]byte, bool) {
	var envelope rpcEnvelope
	if json.Unmarshal([]byte(text), &envelope) != nil {
		return nil, false
	}
	if envelope.ID <= 0 {
		return nil, false
	}
	if envelope.Result == nil && envelope.Error == nil {
		return nil, false
	}
	return []byte(text), true
}
