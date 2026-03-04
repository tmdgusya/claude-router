package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	yaml := `
server:
  port: 8080
  host: "127.0.0.1"

current_task: research

providers:
  claude:
    base_url: ""
    auth_token: ""
    auth_token_env: ""
    timeout_ms: 120000
  glm:
    base_url: "https://api.z.ai/api/anthropic"
    auth_token: "test-glm-token"
    timeout_ms: 300000
    headers:
      anthropic-version: "2023-06-01"

tier_patterns:
  haiku: ["haiku", "glm-4.7-flash"]
  sonnet: ["sonnet", "glm-5"]
  opus: ["opus"]

task_types:
  research:
    haiku:
      - provider: glm
        weight: 80
        model: "glm-4.7-flash"
    sonnet:
      - provider: claude
        weight: 100
    opus:
      - provider: claude
        weight: 100
  default:
    haiku:
      - provider: claude
        weight: 100
    sonnet:
      - provider: claude
        weight: 100
    opus:
      - provider: claude
        weight: 100

fallback:
  enabled: true
  max_retries: 2

logging:
  level: "info"
  file: "logs/router.log"
  token_stats_file: "logs/tokens.json"
`
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	os.WriteFile(path, []byte(yaml), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if cfg.Server.Port != 8080 {
		t.Errorf("expected port 8080, got %d", cfg.Server.Port)
	}
	if cfg.CurrentTask != "research" {
		t.Errorf("expected current_task research, got %s", cfg.CurrentTask)
	}
	if len(cfg.Providers) != 2 {
		t.Errorf("expected 2 providers, got %d", len(cfg.Providers))
	}
	glm := cfg.Providers["glm"]
	if glm.AuthToken != "test-glm-token" {
		t.Errorf("expected glm auth_token 'test-glm-token', got '%s'", glm.AuthToken)
	}
	if glm.BaseURL != "https://api.z.ai/api/anthropic" {
		t.Errorf("expected glm base_url, got %s", glm.BaseURL)
	}
	if cfg.Fallback.MaxRetries != 2 {
		t.Errorf("expected max_retries 2, got %d", cfg.Fallback.MaxRetries)
	}
}

func TestResolveAuthToken_DirectValue(t *testing.T) {
	p := ProviderConfig{
		AuthToken: "direct-token",
	}
	token := p.ResolveAuthToken()
	if token != "direct-token" {
		t.Errorf("expected 'direct-token', got '%s'", token)
	}
}

func TestResolveAuthToken_EnvFallback(t *testing.T) {
	t.Setenv("TEST_AUTH_TOKEN", "env-token")
	p := ProviderConfig{
		AuthToken:    "",
		AuthTokenEnv: "TEST_AUTH_TOKEN",
	}
	token := p.ResolveAuthToken()
	if token != "env-token" {
		t.Errorf("expected 'env-token', got '%s'", token)
	}
}

func TestResolveAuthToken_DirectOverridesEnv(t *testing.T) {
	t.Setenv("TEST_AUTH_TOKEN", "env-token")
	p := ProviderConfig{
		AuthToken:    "direct-token",
		AuthTokenEnv: "TEST_AUTH_TOKEN",
	}
	token := p.ResolveAuthToken()
	if token != "direct-token" {
		t.Errorf("expected 'direct-token', got '%s'", token)
	}
}

func TestGetCurrentTaskType(t *testing.T) {
	cfg := &Config{
		CurrentTask: "research",
		TaskTypes: map[string]map[string][]RouteEntry{
			"research": {
				"haiku": {{Provider: "glm", Weight: 100, Model: "glm-4.7-flash"}},
			},
			"default": {
				"haiku": {{Provider: "claude", Weight: 100}},
			},
		},
	}

	routes := cfg.GetRoutes("haiku")
	if len(routes) != 1 || routes[0].Provider != "glm" {
		t.Errorf("expected glm route for research.haiku, got %+v", routes)
	}

	cfg.CurrentTask = "unknown"
	routes = cfg.GetRoutes("haiku")
	if len(routes) != 1 || routes[0].Provider != "claude" {
		t.Errorf("expected claude route for default.haiku, got %+v", routes)
	}
}

func TestSetCurrentTask(t *testing.T) {
	cfg := &Config{
		CurrentTask: "research",
		TaskTypes: map[string]map[string][]RouteEntry{
			"research": {},
			"coding":   {},
		},
	}

	err := cfg.SetCurrentTask("coding")
	if err != nil {
		t.Fatalf("SetCurrentTask failed: %v", err)
	}
	if cfg.CurrentTask != "coding" {
		t.Errorf("expected coding, got %s", cfg.CurrentTask)
	}

	err = cfg.SetCurrentTask("nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent task type")
	}
}
