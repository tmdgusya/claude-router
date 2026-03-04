package provider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/roach/claude-router/internal/config"
)

type Client struct {
	cfg        config.ProviderConfig
	httpClient *http.Client
}

func NewClient(cfg config.ProviderConfig) *Client {
	timeout := time.Duration(cfg.TimeoutMs) * time.Millisecond
	if timeout == 0 {
		timeout = 120 * time.Second
	}
	return &Client{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

func (c *Client) BuildRequest(body []byte, modelOverride string, originalHeaders http.Header) (*http.Request, error) {
	// Rewrite model field if override specified
	if modelOverride != "" {
		var parsed map[string]interface{}
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, fmt.Errorf("parse request body: %w", err)
		}
		parsed["model"] = modelOverride
		var err error
		body, err = json.Marshal(parsed)
		if err != nil {
			return nil, fmt.Errorf("marshal request body: %w", err)
		}
	}

	url := c.cfg.BaseURL + "/v1/messages"
	if c.cfg.BaseURL == "" {
		url = "https://api.anthropic.com/v1/messages"
	}

	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	token := c.cfg.ResolveAuthToken()
	if token != "" {
		// Provider has its own token — use it
		req.Header.Set("x-api-key", token)
	} else if originalHeaders != nil {
		// No provider token — forward original auth headers (OAuth passthrough)
		if v := originalHeaders.Get("x-api-key"); v != "" {
			req.Header.Set("x-api-key", v)
		}
		if v := originalHeaders.Get("Authorization"); v != "" {
			req.Header.Set("Authorization", v)
		}
	}

	for k, v := range c.cfg.Headers {
		req.Header.Set(k, v)
	}

	return req, nil
}

func (c *Client) Do(req *http.Request) (*http.Response, error) {
	return c.httpClient.Do(req)
}
