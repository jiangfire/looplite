// Package llm is the minimal model client of the self-optimization loop
// (A3). It serves exactly two purposes: drafting a template change proposal
// and writing the evaluation note that goes with one. It grants the platform
// no execution ability: the platform still never runs a CLI, never drives an
// agent and never calls a remote tool — the client POSTs text and reads
// text, nothing else.
//
// The wire format is the OpenAI-compatible chat completion, which the common
// self-hosted and hosted endpoints all speak. provider is a label the
// configuration records; the base URL decides the endpoint.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"looplite/internal/credcrypt"
)

// Environment configuration of the client.
const (
	EnvBaseURL = "LOOPLITE_LLM_BASE_URL"
	EnvModel   = "LOOPLITE_LLM_MODEL"
	EnvAPIKey  = "LOOPLITE_LLM_API_KEY"
	EnvTimeout = "LOOPLITE_LLM_TIMEOUT"
)

// ErrNotConfigured means no endpoint is configured: the self-optimization
// loop refuses to fabricate proposals without one.
var ErrNotConfigured = errors.New("llm_not_configured")

// defaultTimeout bounds one completion round.
const defaultTimeout = 60 * time.Second

// Client talks to one chat-completion endpoint.
type Client struct {
	baseURL string
	model   string
	apiKey  string
	http    *http.Client
}

// FromEnv reads the configuration. The API key may arrive sealed with the
// credential keyring (the lf1: prefix), in which case it is opened here and
// only ever held in memory.
func FromEnv(keyring *credcrypt.Keyring) (*Client, error) {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv(EnvBaseURL)), "/")
	model := strings.TrimSpace(os.Getenv(EnvModel))
	key := strings.TrimSpace(os.Getenv(EnvAPIKey))
	if key != "" && credcrypt.IsSealed(key) {
		plain, err := keyring.Open(key, "llm_api_key")
		if err != nil {
			return nil, fmt.Errorf("open the sealed llm api key: %w", err)
		}
		key = string(plain)
	}
	timeout := defaultTimeout
	if raw := strings.TrimSpace(os.Getenv(EnvTimeout)); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			timeout = parsed
		}
	}
	return &Client{
		baseURL: base,
		model:   model,
		apiKey:  key,
		http:    &http.Client{Timeout: timeout},
	}, nil
}

// Configured reports whether the client has an endpoint to talk to.
func (c *Client) Configured() bool {
	return c != nil && c.baseURL != "" && c.model != ""
}

// BaseURL returns the configured endpoint, for the startup log.
func (c *Client) BaseURL() string {
	if c == nil {
		return ""
	}
	return c.baseURL
}

// Model returns the configured model, for the startup log.
func (c *Client) Model() string {
	if c == nil {
		return ""
	}
	return c.model
}

// Complete sends one system-plus-user prompt and returns the model's reply.
func (c *Client) Complete(ctx context.Context, system, user string) (string, error) {
	if !c.Configured() {
		return "", ErrNotConfigured
	}
	payload, err := json.Marshal(map[string]any{
		"model": c.model,
		"messages": []map[string]string{
			{"role": RoleSystem, "content": system},
			{"role": RoleUser, "content": user},
		},
		"temperature": 0.2,
	})
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 16<<20))
	if err != nil {
		return "", err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("llm answered %d: %s", response.StatusCode, truncate(raw, 512))
	}
	var answer struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		return "", fmt.Errorf("llm answer does not parse: %w", err)
	}
	if len(answer.Choices) == 0 {
		return "", errors.New("llm answered no choice")
	}
	return answer.Choices[0].Message.Content, nil
}

// Role names of the chat messages.
const (
	RoleSystem = "system"
	RoleUser   = "user"
)

func truncate(raw []byte, limit int) string {
	text := strings.TrimSpace(string(raw))
	if len(text) > limit {
		return text[:limit] + "…"
	}
	return text
}
