# Claude Router Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Build a Go HTTP proxy that routes Claude Code `/v1/messages` requests to multiple LLM providers (Claude/GLM/Kimi) with weighted distribution per task-type and model-tier.

**Architecture:** A single Go binary runs an HTTP server on localhost:8080. It intercepts Anthropic Messages API requests, detects the model tier (haiku/sonnet/opus), looks up the current task type's weight table, picks a provider via weighted random, rewrites the request (model name, auth, URL), forwards it, and streams the SSE response back. A companion CLI binary (`cr`) controls task-type switching via a REST control API.

**Tech Stack:** Go 1.22+, gopkg.in/yaml.v3, github.com/fsnotify/fsnotify, net/http (stdlib)

**Design doc:** `docs/plans/2026-03-03-claude-router-design.md`

---

### Task 1: Project Scaffolding

**Files:**
- Create: `go.mod`
- Create: `Makefile`
- Create: `.gitignore`
- Create: `cmd/router/main.go` (stub)
- Create: `cmd/cr/main.go` (stub)

**Step 1: Initialize Go module**

```bash
cd /home/roach/claude-router
go mod init github.com/roach/claude-router
```

**Step 2: Create directory structure**

```bash
mkdir -p cmd/router cmd/cr internal/config internal/proxy internal/router internal/provider internal/control internal/logging logs
```

**Step 3: Create .gitignore**

Create `.gitignore`:
```
# Binaries
claude-router
cr
/bin/

# Config with secrets
config.yaml

# Logs
logs/

# Go
*.exe
*.test
*.out

# IDE
.idea/
.vscode/
*.swp

# OS
.DS_Store

# OMC
.omc/
```

**Step 4: Create stub main files**

Create `cmd/router/main.go`:
```go
package main

import "fmt"

func main() {
	fmt.Println("claude-router starting...")
}
```

Create `cmd/cr/main.go`:
```go
package main

import "fmt"

func main() {
	fmt.Println("cr - claude-router CLI")
}
```

**Step 5: Create Makefile**

Create `Makefile`:
```makefile
.PHONY: build run test clean

build:
	go build -o bin/claude-router ./cmd/router
	go build -o bin/cr ./cmd/cr

run: build
	./bin/claude-router

test:
	go test ./... -v -count=1

clean:
	rm -rf bin/ logs/
```

**Step 6: Verify build**

```bash
make build
```

Expected: Two binaries in `bin/`

**Step 7: Add dependencies**

```bash
go get gopkg.in/yaml.v3
go get github.com/fsnotify/fsnotify
```

**Step 8: Commit**

```bash
git init
git add .
git commit -m "chore: scaffold claude-router Go project"
```

---

### Task 2: Config Manager

**Files:**
- Create: `internal/config/config.go`
- Create: `internal/config/config_test.go`
- Create: `config.example.yaml`

**Step 1: Write the failing test**

Create `internal/config/config_test.go`:
```go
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
```

**Step 2: Run test to verify it fails**

```bash
go test ./internal/config/ -v
```

Expected: FAIL — types not defined

**Step 3: Write implementation**

Create `internal/config/config.go`:
```go
package config

import (
	"fmt"
	"os"
	"sync"

	"gopkg.in/yaml.v3"
)

type ServerConfig struct {
	Port int    `yaml:"port"`
	Host string `yaml:"host"`
}

type ProviderConfig struct {
	BaseURL        string            `yaml:"base_url"`
	AuthToken      string            `yaml:"auth_token"`
	AuthTokenEnv   string            `yaml:"auth_token_env"`
	TimeoutMs      int               `yaml:"timeout_ms"`
	MaxConcurrent  int               `yaml:"max_concurrent"` // 0 = unlimited
	Headers        map[string]string `yaml:"headers"`
}

func (p *ProviderConfig) ResolveAuthToken() string {
	if p.AuthToken != "" {
		return p.AuthToken
	}
	if p.AuthTokenEnv != "" {
		return os.Getenv(p.AuthTokenEnv)
	}
	return ""
}

type RouteEntry struct {
	Provider string `yaml:"provider"`
	Weight   int    `yaml:"weight"`
	Model    string `yaml:"model"`
}

type FallbackConfig struct {
	Enabled    bool `yaml:"enabled"`
	MaxRetries int  `yaml:"max_retries"`
}

type LoggingConfig struct {
	Level          string `yaml:"level"`
	File           string `yaml:"file"`
	TokenStatsFile string `yaml:"token_stats_file"`
}

type Config struct {
	mu           sync.RWMutex
	Server       ServerConfig                          `yaml:"server"`
	CurrentTask  string                                `yaml:"current_task"`
	Providers    map[string]ProviderConfig              `yaml:"providers"`
	TierPatterns map[string][]string                   `yaml:"tier_patterns"`
	TaskTypes    map[string]map[string][]RouteEntry    `yaml:"task_types"`
	Fallback     FallbackConfig                        `yaml:"fallback"`
	Logging      LoggingConfig                         `yaml:"logging"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	return &cfg, nil
}

func (c *Config) GetRoutes(tier string) []RouteEntry {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if taskRoutes, ok := c.TaskTypes[c.CurrentTask]; ok {
		if routes, ok := taskRoutes[tier]; ok {
			return routes
		}
	}
	if taskRoutes, ok := c.TaskTypes["default"]; ok {
		if routes, ok := taskRoutes[tier]; ok {
			return routes
		}
	}
	return nil
}

func (c *Config) SetCurrentTask(taskType string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.TaskTypes[taskType]; !ok {
		return fmt.Errorf("unknown task type: %s", taskType)
	}
	c.CurrentTask = taskType
	return nil
}

func (c *Config) GetCurrentTask() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.CurrentTask
}

func (c *Config) GetProvider(name string) (ProviderConfig, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	p, ok := c.Providers[name]
	return p, ok
}
```

**Step 4: Run tests**

```bash
go test ./internal/config/ -v
```

Expected: ALL PASS

**Step 5: Commit**

```bash
git add internal/config/ go.mod go.sum
git commit -m "feat: add config manager with YAML loading and auth token resolution"
```

---

### Task 3: Tier Detector

**Files:**
- Create: `internal/router/tier.go`
- Create: `internal/router/tier_test.go`

**Step 1: Write the failing test**

Create `internal/router/tier_test.go`:
```go
package router

import (
	"testing"
)

func TestDetectTier(t *testing.T) {
	patterns := map[string][]string{
		"haiku":  {"haiku", "glm-4.7-flash"},
		"sonnet": {"sonnet", "glm-5", "kimi-k2.5"},
		"opus":   {"opus"},
	}
	detector := NewTierDetector(patterns)

	tests := []struct {
		model string
		want  string
	}{
		{"claude-haiku-4-5-20251001", "haiku"},
		{"claude-sonnet-4-6", "sonnet"},
		{"claude-opus-4-6", "opus"},
		{"glm-4.7-flash", "haiku"},
		{"glm-5", "sonnet"},
		{"kimi-k2.5", "sonnet"},
		{"unknown-model", "sonnet"}, // default fallback
	}

	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			got := detector.Detect(tt.model)
			if got != tt.want {
				t.Errorf("Detect(%q) = %q, want %q", tt.model, got, tt.want)
			}
		})
	}
}
```

**Step 2: Run test to verify it fails**

```bash
go test ./internal/router/ -v -run TestDetectTier
```

Expected: FAIL

**Step 3: Write implementation**

Create `internal/router/tier.go`:
```go
package router

import "strings"

type TierDetector struct {
	patterns map[string][]string
}

func NewTierDetector(patterns map[string][]string) *TierDetector {
	return &TierDetector{patterns: patterns}
}

func (d *TierDetector) Detect(model string) string {
	lower := strings.ToLower(model)
	for tier, keywords := range d.patterns {
		for _, kw := range keywords {
			if strings.Contains(lower, strings.ToLower(kw)) {
				return tier
			}
		}
	}
	return "sonnet" // default
}
```

**Step 4: Run tests**

```bash
go test ./internal/router/ -v -run TestDetectTier
```

Expected: ALL PASS

**Step 5: Commit**

```bash
git add internal/router/tier.go internal/router/tier_test.go
git commit -m "feat: add tier detector for model name to tier mapping"
```

---

### Task 4: Weighted Selector

**Files:**
- Create: `internal/router/selector.go`
- Create: `internal/router/selector_test.go`

**Step 1: Write the failing test**

Create `internal/router/selector_test.go`:
```go
package router

import (
	"testing"

	"github.com/roach/claude-router/internal/config"
)

func TestWeightedSelect(t *testing.T) {
	routes := []config.RouteEntry{
		{Provider: "glm", Weight: 80, Model: "glm-5"},
		{Provider: "claude", Weight: 20},
	}

	selector := NewWeightedSelector()
	counts := map[string]int{}
	n := 10000

	for i := 0; i < n; i++ {
		entry := selector.Select(routes)
		counts[entry.Provider]++
	}

	// GLM should be ~80% (allow 5% tolerance)
	glmRatio := float64(counts["glm"]) / float64(n)
	if glmRatio < 0.75 || glmRatio > 0.85 {
		t.Errorf("glm ratio %.2f outside expected range [0.75, 0.85]", glmRatio)
	}
}

func TestWeightedSelect_SingleProvider(t *testing.T) {
	routes := []config.RouteEntry{
		{Provider: "claude", Weight: 100},
	}

	selector := NewWeightedSelector()
	entry := selector.Select(routes)
	if entry.Provider != "claude" {
		t.Errorf("expected claude, got %s", entry.Provider)
	}
}

func TestWeightedSelect_ExcludeProvider(t *testing.T) {
	routes := []config.RouteEntry{
		{Provider: "glm", Weight: 80, Model: "glm-5"},
		{Provider: "claude", Weight: 20},
	}

	selector := NewWeightedSelector()
	entry := selector.SelectExcluding(routes, map[string]bool{"glm": true})
	if entry.Provider != "claude" {
		t.Errorf("expected claude after excluding glm, got %s", entry.Provider)
	}
}

func TestWeightedSelect_AllExcluded(t *testing.T) {
	routes := []config.RouteEntry{
		{Provider: "glm", Weight: 100},
	}

	selector := NewWeightedSelector()
	entry := selector.SelectExcluding(routes, map[string]bool{"glm": true})
	if entry != nil {
		t.Errorf("expected nil when all excluded, got %+v", entry)
	}
}
```

**Step 2: Run test to verify it fails**

```bash
go test ./internal/router/ -v -run TestWeightedSelect
```

Expected: FAIL

**Step 3: Write implementation**

Create `internal/router/selector.go`:
```go
package router

import (
	"math/rand"

	"github.com/roach/claude-router/internal/config"
)

type WeightedSelector struct{}

func NewWeightedSelector() *WeightedSelector {
	return &WeightedSelector{}
}

func (s *WeightedSelector) Select(routes []config.RouteEntry) *config.RouteEntry {
	return s.SelectExcluding(routes, nil)
}

func (s *WeightedSelector) SelectExcluding(routes []config.RouteEntry, exclude map[string]bool) *config.RouteEntry {
	totalWeight := 0
	for _, r := range routes {
		if exclude != nil && exclude[r.Provider] {
			continue
		}
		totalWeight += r.Weight
	}
	if totalWeight == 0 {
		return nil
	}

	pick := rand.Intn(totalWeight)
	cumulative := 0
	for i := range routes {
		if exclude != nil && exclude[routes[i].Provider] {
			continue
		}
		cumulative += routes[i].Weight
		if pick < cumulative {
			return &routes[i]
		}
	}
	return nil
}
```

**Step 4: Run tests**

```bash
go test ./internal/router/ -v -run TestWeightedSelect
```

Expected: ALL PASS

**Step 5: Commit**

```bash
git add internal/router/selector.go internal/router/selector_test.go
git commit -m "feat: add weighted selector with exclude support for fallback"
```

---

### Task 5: Concurrency Limiter

**Files:**
- Create: `internal/router/limiter.go`
- Create: `internal/router/limiter_test.go`

**Step 1: Write the failing test**

Create `internal/router/limiter_test.go`:
```go
package router

import (
	"testing"
)

func TestLimiter_Acquire(t *testing.T) {
	lm := NewLimiterMap(map[string]int{
		"glm":  2,
		"kimi": 0, // unlimited
	})

	// glm: acquire 2 slots
	if !lm.TryAcquire("glm") {
		t.Error("expected first glm acquire to succeed")
	}
	if !lm.TryAcquire("glm") {
		t.Error("expected second glm acquire to succeed")
	}
	// glm: 3rd should fail
	if lm.TryAcquire("glm") {
		t.Error("expected third glm acquire to fail (limit 2)")
	}

	// release one, then acquire again
	lm.Release("glm")
	if !lm.TryAcquire("glm") {
		t.Error("expected glm acquire to succeed after release")
	}
}

func TestLimiter_Unlimited(t *testing.T) {
	lm := NewLimiterMap(map[string]int{
		"kimi": 0, // unlimited
	})

	// Should always succeed
	for i := 0; i < 100; i++ {
		if !lm.TryAcquire("kimi") {
			t.Fatalf("unlimited provider should always succeed, failed at %d", i)
		}
	}
}

func TestLimiter_UnknownProvider(t *testing.T) {
	lm := NewLimiterMap(map[string]int{})

	// Unknown provider = unlimited
	if !lm.TryAcquire("unknown") {
		t.Error("unknown provider should be unlimited")
	}
}

func TestLimiter_ActiveCount(t *testing.T) {
	lm := NewLimiterMap(map[string]int{
		"glm": 5,
	})

	lm.TryAcquire("glm")
	lm.TryAcquire("glm")

	if got := lm.ActiveCount("glm"); got != 2 {
		t.Errorf("expected active count 2, got %d", got)
	}

	lm.Release("glm")
	if got := lm.ActiveCount("glm"); got != 1 {
		t.Errorf("expected active count 1, got %d", got)
	}
}
```

**Step 2: Run test to verify it fails**

```bash
go test ./internal/router/ -v -run TestLimiter
```

Expected: FAIL

**Step 3: Write implementation**

Create `internal/router/limiter.go`:
```go
package router

import "sync"

// LimiterMap manages per-provider concurrency semaphores.
type LimiterMap struct {
	mu       sync.Mutex
	limiters map[string]*semaphore
}

type semaphore struct {
	max    int
	active int
}

func NewLimiterMap(limits map[string]int) *LimiterMap {
	lm := &LimiterMap{
		limiters: make(map[string]*semaphore),
	}
	for name, max := range limits {
		if max > 0 {
			lm.limiters[name] = &semaphore{max: max}
		}
	}
	return lm
}

// TryAcquire attempts to claim a slot. Returns false if at capacity.
func (lm *LimiterMap) TryAcquire(provider string) bool {
	lm.mu.Lock()
	defer lm.mu.Unlock()

	sem, ok := lm.limiters[provider]
	if !ok {
		return true // no limit configured = unlimited
	}
	if sem.active >= sem.max {
		return false
	}
	sem.active++
	return true
}

// Release frees a slot for the given provider.
func (lm *LimiterMap) Release(provider string) {
	lm.mu.Lock()
	defer lm.mu.Unlock()

	sem, ok := lm.limiters[provider]
	if !ok {
		return
	}
	if sem.active > 0 {
		sem.active--
	}
}

// ActiveCount returns the current active request count for a provider.
func (lm *LimiterMap) ActiveCount(provider string) int {
	lm.mu.Lock()
	defer lm.mu.Unlock()

	sem, ok := lm.limiters[provider]
	if !ok {
		return 0
	}
	return sem.active
}
```

**Step 4: Run tests**

```bash
go test ./internal/router/ -v -run TestLimiter
```

Expected: ALL PASS

**Step 5: Commit**

```bash
git add internal/router/limiter.go internal/router/limiter_test.go
git commit -m "feat: add per-provider concurrency limiter"
```

---

### Task 6: Provider Client

**Files:**
- Create: `internal/provider/provider.go`
- Create: `internal/provider/provider_test.go`

**Step 1: Write the failing test**

Create `internal/provider/provider_test.go`:
```go
package provider

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/roach/claude-router/internal/config"
)

func TestBuildRequest(t *testing.T) {
	cfg := config.ProviderConfig{
		BaseURL:   "https://api.example.com/v1",
		AuthToken: "test-token",
		TimeoutMs: 5000,
		Headers: map[string]string{
			"anthropic-version": "2023-06-01",
		},
	}

	body := `{"model":"claude-sonnet-4-6","messages":[{"role":"user","content":"hi"}],"max_tokens":100,"stream":true}`
	client := NewClient(cfg)
	req, err := client.BuildRequest([]byte(body), "glm-5")
	if err != nil {
		t.Fatalf("BuildRequest failed: %v", err)
	}

	if req.URL.String() != "https://api.example.com/v1/v1/messages" {
		t.Errorf("unexpected URL: %s", req.URL.String())
	}
	if req.Header.Get("x-api-key") != "test-token" {
		t.Errorf("expected x-api-key test-token, got %s", req.Header.Get("x-api-key"))
	}
	if req.Header.Get("anthropic-version") != "2023-06-01" {
		t.Errorf("expected anthropic-version header")
	}

	// Verify model was rewritten in body
	bodyBytes, _ := io.ReadAll(req.Body)
	if !strings.Contains(string(bodyBytes), `"model":"glm-5"`) {
		t.Errorf("expected model rewrite to glm-5 in body: %s", string(bodyBytes))
	}
}

func TestDoRequest_Stream(t *testing.T) {
	mockSSE := "event: message_start\ndata: {\"type\":\"message_start\"}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		w.Write([]byte(mockSSE))
	}))
	defer server.Close()

	cfg := config.ProviderConfig{
		BaseURL:   server.URL,
		AuthToken: "test",
		TimeoutMs: 5000,
	}
	client := NewClient(cfg)
	body := `{"model":"test","messages":[],"max_tokens":100,"stream":true}`
	req, _ := client.BuildRequest([]byte(body), "")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
}
```

**Step 2: Run test to verify it fails**

```bash
go test ./internal/provider/ -v
```

Expected: FAIL

**Step 3: Write implementation**

Create `internal/provider/provider.go`:
```go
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

func (c *Client) BuildRequest(body []byte, modelOverride string) (*http.Request, error) {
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
		req.Header.Set("x-api-key", token)
	}

	for k, v := range c.cfg.Headers {
		req.Header.Set(k, v)
	}

	return req, nil
}

func (c *Client) Do(req *http.Request) (*http.Response, error) {
	return c.httpClient.Do(req)
}
```

**Step 4: Run tests**

```bash
go test ./internal/provider/ -v
```

Expected: ALL PASS

**Step 5: Commit**

```bash
git add internal/provider/
git commit -m "feat: add provider client with model rewrite and auth handling"
```

---

### Task 7: SSE Stream Passthrough

**Files:**
- Create: `internal/proxy/stream.go`
- Create: `internal/proxy/stream_test.go`

**Step 1: Write the failing test**

Create `internal/proxy/stream_test.go`:
```go
package proxy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStreamPassthrough(t *testing.T) {
	sseData := "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":10,\"output_tokens\":0}}}\n\nevent: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Hello\"}}\n\nevent: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":5}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"

	mockProvider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(200)
		flusher, _ := w.(http.Flusher)
		w.Write([]byte(sseData))
		flusher.Flush()
	}))
	defer mockProvider.Close()

	resp, err := http.Get(mockProvider.URL)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	recorder := httptest.NewRecorder()
	usage, err := StreamResponse(recorder, resp)
	if err != nil {
		t.Fatalf("StreamResponse failed: %v", err)
	}

	result := recorder.Body.String()
	if !strings.Contains(result, "message_start") {
		t.Error("missing message_start in output")
	}
	if !strings.Contains(result, "Hello") {
		t.Error("missing content delta in output")
	}
	if usage.InputTokens != 10 {
		t.Errorf("expected input_tokens 10, got %d", usage.InputTokens)
	}
	if usage.OutputTokens != 5 {
		t.Errorf("expected output_tokens 5, got %d", usage.OutputTokens)
	}
}

func TestStreamNonSSE(t *testing.T) {
	// Non-streaming JSON response
	jsonBody := `{"id":"msg_123","type":"message","content":[{"type":"text","text":"Hi"}],"usage":{"input_tokens":8,"output_tokens":3}}`

	mockProvider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(jsonBody))
	}))
	defer mockProvider.Close()

	resp, err := http.Get(mockProvider.URL)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	recorder := httptest.NewRecorder()
	usage, err := StreamResponse(recorder, resp)
	if err != nil {
		t.Fatalf("StreamResponse failed: %v", err)
	}

	if !strings.Contains(recorder.Body.String(), "msg_123") {
		t.Error("expected JSON response passed through")
	}
	if usage.InputTokens != 8 {
		t.Errorf("expected input_tokens 8, got %d", usage.InputTokens)
	}
}
```

**Step 2: Run test to verify it fails**

```bash
go test ./internal/proxy/ -v
```

Expected: FAIL

**Step 3: Write implementation**

Create `internal/proxy/stream.go`:
```go
package proxy

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

func StreamResponse(w http.ResponseWriter, resp *http.Response) (*Usage, error) {
	// Copy response headers
	for k, vals := range resp.Header {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)

	contentType := resp.Header.Get("Content-Type")
	usage := &Usage{}

	if strings.Contains(contentType, "text/event-stream") {
		return streamSSE(w, resp.Body, usage)
	}
	return streamJSON(w, resp.Body, usage)
}

func streamSSE(w http.ResponseWriter, body io.Reader, usage *Usage) (*Usage, error) {
	flusher, canFlush := w.(http.Flusher)
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()

		// Extract usage from SSE data lines
		if strings.HasPrefix(line, "data: ") {
			data := line[6:]
			extractUsage(data, usage)
		}

		w.Write([]byte(line + "\n"))
		if canFlush && (line == "" || strings.HasPrefix(line, "data: ")) {
			flusher.Flush()
		}
	}

	if err := scanner.Err(); err != nil {
		return usage, err
	}
	return usage, nil
}

func streamJSON(w http.ResponseWriter, body io.Reader, usage *Usage) (*Usage, error) {
	data, err := io.ReadAll(body)
	if err != nil {
		return usage, err
	}

	// Try to extract usage from JSON response
	var msg struct {
		Usage *Usage `json:"usage"`
	}
	json.Unmarshal(data, &msg)
	if msg.Usage != nil {
		*usage = *msg.Usage
	}

	w.Write(data)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
	return usage, nil
}

func extractUsage(data string, usage *Usage) {
	// message_start contains input_tokens
	var evt struct {
		Type    string `json:"type"`
		Message *struct {
			Usage *Usage `json:"usage"`
		} `json:"message"`
		Usage *Usage `json:"usage"`
	}
	if err := json.Unmarshal([]byte(data), &evt); err != nil {
		return
	}
	if evt.Message != nil && evt.Message.Usage != nil {
		if evt.Message.Usage.InputTokens > 0 {
			usage.InputTokens = evt.Message.Usage.InputTokens
		}
		if evt.Message.Usage.OutputTokens > 0 {
			usage.OutputTokens = evt.Message.Usage.OutputTokens
		}
	}
	// message_delta contains output_tokens
	if evt.Usage != nil {
		if evt.Usage.OutputTokens > 0 {
			usage.OutputTokens = evt.Usage.OutputTokens
		}
		if evt.Usage.InputTokens > 0 {
			usage.InputTokens = evt.Usage.InputTokens
		}
	}
}
```

**Step 4: Run tests**

```bash
go test ./internal/proxy/ -v
```

Expected: ALL PASS

**Step 5: Commit**

```bash
git add internal/proxy/
git commit -m "feat: add SSE stream passthrough with token usage extraction"
```

---

### Task 8: Proxy Handler (main request handler)

**Files:**
- Create: `internal/proxy/handler.go`
- Create: `internal/proxy/handler_test.go`

**Step 1: Write the failing test**

Create `internal/proxy/handler_test.go`:
```go
package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/roach/claude-router/internal/config"
)

func TestProxyHandler_RoutesToProvider(t *testing.T) {
	mockProvider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"model":"glm-5"`) {
			t.Errorf("expected model rewrite to glm-5, got: %s", string(body))
		}
		if r.Header.Get("x-api-key") != "test-glm-token" {
			t.Errorf("expected x-api-key test-glm-token, got: %s", r.Header.Get("x-api-key"))
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"msg_1","type":"message","content":[{"type":"text","text":"ok"}],"usage":{"input_tokens":5,"output_tokens":2}}`))
	}))
	defer mockProvider.Close()

	cfg := &config.Config{
		CurrentTask: "coding",
		Providers: map[string]config.ProviderConfig{
			"glm": {
				BaseURL:   mockProvider.URL,
				AuthToken: "test-glm-token",
				TimeoutMs: 5000,
			},
		},
		TierPatterns: map[string][]string{
			"sonnet": {"sonnet"},
			"haiku":  {"haiku"},
			"opus":   {"opus"},
		},
		TaskTypes: map[string]map[string][]config.RouteEntry{
			"coding": {
				"sonnet": {{Provider: "glm", Weight: 100, Model: "glm-5"}},
			},
		},
		Fallback: config.FallbackConfig{Enabled: false},
	}

	handler := NewHandler(cfg)
	body := `{"model":"claude-sonnet-4-6","messages":[{"role":"user","content":"hi"}],"max_tokens":100}`
	req := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "msg_1") {
		t.Errorf("expected response body, got: %s", w.Body.String())
	}
}

func TestProxyHandler_Fallback(t *testing.T) {
	failServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte(`{"error":"internal"}`))
	}))
	defer failServer.Close()

	okServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"msg_2","type":"message","content":[{"type":"text","text":"fallback ok"}],"usage":{"input_tokens":3,"output_tokens":1}}`))
	}))
	defer okServer.Close()

	cfg := &config.Config{
		CurrentTask: "coding",
		Providers: map[string]config.ProviderConfig{
			"glm":    {BaseURL: failServer.URL, AuthToken: "a", TimeoutMs: 2000},
			"claude": {BaseURL: okServer.URL, AuthToken: "b", TimeoutMs: 2000},
		},
		TierPatterns: map[string][]string{
			"sonnet": {"sonnet"},
		},
		TaskTypes: map[string]map[string][]config.RouteEntry{
			"coding": {
				"sonnet": {
					{Provider: "glm", Weight: 90, Model: "glm-5"},
					{Provider: "claude", Weight: 10},
				},
			},
		},
		Fallback: config.FallbackConfig{Enabled: true, MaxRetries: 2},
	}

	handler := NewHandler(cfg)
	body := `{"model":"claude-sonnet-4-6","messages":[],"max_tokens":100}`

	// Run multiple times to ensure fallback works when glm is picked first
	found := false
	for i := 0; i < 50; i++ {
		req := httptest.NewRequest("POST", "/v1/messages", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code == 200 && strings.Contains(w.Body.String(), "fallback ok") {
			found = true
			break
		}
	}
	if !found {
		t.Error("fallback to claude never triggered after glm failures")
	}
}
```

**Step 2: Run test to verify it fails**

```bash
go test ./internal/proxy/ -v -run TestProxyHandler
```

Expected: FAIL

**Step 3: Write implementation**

Create `internal/proxy/handler.go`:
```go
package proxy

import (
	"io"
	"log"
	"net/http"

	"github.com/roach/claude-router/internal/config"
	"github.com/roach/claude-router/internal/provider"
	"github.com/roach/claude-router/internal/router"
)

type Handler struct {
	cfg      *config.Config
	detector *router.TierDetector
	selector *router.WeightedSelector
	limiter  *router.LimiterMap
}

func NewHandler(cfg *config.Config) *Handler {
	// Build concurrency limits from provider configs
	limits := make(map[string]int)
	for name, p := range cfg.Providers {
		limits[name] = p.MaxConcurrent
	}
	return &Handler{
		cfg:      cfg,
		detector: router.NewTierDetector(cfg.TierPatterns),
		selector: router.NewWeightedSelector(),
		limiter:  router.NewLimiterMap(limits),
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, `{"error":"failed to read request body"}`, http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	model := extractModel(body)
	tier := h.detector.Detect(model)
	routes := h.cfg.GetRoutes(tier)

	if len(routes) == 0 {
		http.Error(w, `{"error":"no routes configured for tier"}`, http.StatusBadGateway)
		return
	}

	excluded := map[string]bool{}
	maxAttempts := 1
	if h.cfg.Fallback.Enabled {
		maxAttempts = h.cfg.Fallback.MaxRetries + 1
	}

	for attempt := 0; attempt < maxAttempts; attempt++ {
		entry := h.selector.SelectExcluding(routes, excluded)
		if entry == nil {
			break
		}

		provCfg, ok := h.cfg.GetProvider(entry.Provider)
		if !ok {
			excluded[entry.Provider] = true
			continue
		}

		// Check concurrency limit
		if !h.limiter.TryAcquire(entry.Provider) {
			log.Printf("provider %s at concurrency limit (%d active), trying next",
				entry.Provider, h.limiter.ActiveCount(entry.Provider))
			excluded[entry.Provider] = true
			continue
		}

		client := provider.NewClient(provCfg)
		req, err := client.BuildRequest(body, entry.Model)
		if err != nil {
			h.limiter.Release(entry.Provider)
			log.Printf("build request failed for %s: %v", entry.Provider, err)
			excluded[entry.Provider] = true
			continue
		}

		resp, err := client.Do(req)
		if err != nil {
			h.limiter.Release(entry.Provider)
			log.Printf("request to %s failed: %v", entry.Provider, err)
			excluded[entry.Provider] = true
			continue
		}

		if resp.StatusCode >= 500 {
			resp.Body.Close()
			h.limiter.Release(entry.Provider)
			log.Printf("provider %s returned %d, trying fallback", entry.Provider, resp.StatusCode)
			excluded[entry.Provider] = true
			continue
		}

		defer resp.Body.Close()
		usage, err := StreamResponse(w, resp)
		h.limiter.Release(entry.Provider) // release after stream completes
		if err != nil {
			log.Printf("stream error from %s: %v", entry.Provider, err)
		}

		log.Printf("routed %s/%s → %s (in:%d out:%d)",
			h.cfg.GetCurrentTask(), tier, entry.Provider,
			usage.InputTokens, usage.OutputTokens)
		return
	}

	http.Error(w, `{"error":"all providers failed"}`, http.StatusBadGateway)
}

func extractModel(body []byte) string {
	// Simple extraction without full JSON parse
	// Look for "model":"<value>"
	needle := `"model":"`
	s := string(body)
	idx := 0
	for {
		i := indexOf(s[idx:], needle)
		if i == -1 {
			return ""
		}
		start := idx + i + len(needle)
		end := indexOf(s[start:], `"`)
		if end == -1 {
			return ""
		}
		return s[start : start+end]
	}
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
```

**Step 4: Run tests**

```bash
go test ./internal/proxy/ -v
```

Expected: ALL PASS

**Step 5: Commit**

```bash
git add internal/proxy/handler.go internal/proxy/handler_test.go
git commit -m "feat: add proxy handler with routing, model rewrite, and fallback"
```

---

### Task 9: Logging & Token Stats

**Files:**
- Create: `internal/logging/logger.go`
- Create: `internal/logging/logger_test.go`

**Step 1: Write the failing test**

Create `internal/logging/logger_test.go`:
```go
package logging

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecordUsage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tokens.json")

	stats := NewTokenStats(path)
	stats.Record("glm", "sonnet", 100, 50)
	stats.Record("glm", "sonnet", 200, 100)
	stats.Record("claude", "opus", 500, 300)

	summary := stats.Summary()
	if summary["glm"].TotalInput != 300 {
		t.Errorf("expected glm input 300, got %d", summary["glm"].TotalInput)
	}
	if summary["glm"].TotalOutput != 150 {
		t.Errorf("expected glm output 150, got %d", summary["glm"].TotalOutput)
	}
	if summary["glm"].RequestCount != 2 {
		t.Errorf("expected glm count 2, got %d", summary["glm"].RequestCount)
	}
	if summary["claude"].RequestCount != 1 {
		t.Errorf("expected claude count 1, got %d", summary["claude"].RequestCount)
	}
}

func TestSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tokens.json")

	stats := NewTokenStats(path)
	stats.Record("glm", "haiku", 100, 50)
	err := stats.Save()
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Verify file exists
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Fatal("stats file not created")
	}

	stats2 := NewTokenStats(path)
	err = stats2.Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	summary := stats2.Summary()
	if summary["glm"].TotalInput != 100 {
		t.Errorf("expected loaded glm input 100, got %d", summary["glm"].TotalInput)
	}
}

func TestReset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tokens.json")

	stats := NewTokenStats(path)
	stats.Record("glm", "haiku", 100, 50)
	stats.Reset()

	summary := stats.Summary()
	if len(summary) != 0 {
		t.Errorf("expected empty summary after reset, got %+v", summary)
	}
}
```

**Step 2: Run test to verify it fails**

```bash
go test ./internal/logging/ -v
```

Expected: FAIL

**Step 3: Write implementation**

Create `internal/logging/logger.go`:
```go
package logging

import (
	"encoding/json"
	"os"
	"sync"
)

type ProviderStats struct {
	TotalInput   int            `json:"total_input"`
	TotalOutput  int            `json:"total_output"`
	RequestCount int            `json:"request_count"`
	ByTier       map[string]int `json:"by_tier"`
}

type TokenStats struct {
	mu    sync.Mutex
	path  string
	stats map[string]*ProviderStats
}

func NewTokenStats(path string) *TokenStats {
	return &TokenStats{
		path:  path,
		stats: make(map[string]*ProviderStats),
	}
}

func (ts *TokenStats) Record(provider, tier string, input, output int) {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	s, ok := ts.stats[provider]
	if !ok {
		s = &ProviderStats{ByTier: make(map[string]int)}
		ts.stats[provider] = s
	}
	s.TotalInput += input
	s.TotalOutput += output
	s.RequestCount++
	s.ByTier[tier] += input + output
}

func (ts *TokenStats) Summary() map[string]*ProviderStats {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	result := make(map[string]*ProviderStats)
	for k, v := range ts.stats {
		cp := *v
		cp.ByTier = make(map[string]int)
		for tk, tv := range v.ByTier {
			cp.ByTier[tk] = tv
		}
		result[k] = &cp
	}
	return result
}

func (ts *TokenStats) Save() error {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	data, err := json.MarshalIndent(ts.stats, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ts.path, data, 0644)
}

func (ts *TokenStats) Load() error {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	data, err := os.ReadFile(ts.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return json.Unmarshal(data, &ts.stats)
}

func (ts *TokenStats) Reset() {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.stats = make(map[string]*ProviderStats)
}
```

**Step 4: Run tests**

```bash
go test ./internal/logging/ -v
```

Expected: ALL PASS

**Step 5: Commit**

```bash
git add internal/logging/
git commit -m "feat: add token stats tracking with save/load/reset"
```

---

### Task 10: Control API

**Files:**
- Create: `internal/control/api.go`
- Create: `internal/control/api_test.go`

**Step 1: Write the failing test**

Create `internal/control/api_test.go`:
```go
package control

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/roach/claude-router/internal/config"
	"github.com/roach/claude-router/internal/logging"
)

func testConfig() *config.Config {
	return &config.Config{
		CurrentTask: "research",
		TaskTypes: map[string]map[string][]config.RouteEntry{
			"research": {"sonnet": {{Provider: "glm", Weight: 100}}},
			"coding":   {"sonnet": {{Provider: "claude", Weight: 100}}},
		},
	}
}

func TestGetStatus(t *testing.T) {
	cfg := testConfig()
	stats := logging.NewTokenStats("")
	api := NewAPI(cfg, stats, "")

	req := httptest.NewRequest("GET", "/api/status", nil)
	w := httptest.NewRecorder()
	api.HandleStatus(w, req)

	if w.Code != 200 {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "research") {
		t.Error("expected current task in response")
	}
}

func TestSetTaskType(t *testing.T) {
	cfg := testConfig()
	stats := logging.NewTokenStats("")
	api := NewAPI(cfg, stats, "")

	req := httptest.NewRequest("PUT", "/api/task-type", strings.NewReader(`{"task_type":"coding"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	api.HandleSetTaskType(w, req)

	if w.Code != 200 {
		t.Errorf("expected 200, got %d", w.Code)
	}
	if cfg.GetCurrentTask() != "coding" {
		t.Errorf("expected coding, got %s", cfg.GetCurrentTask())
	}
}

func TestSetTaskType_Invalid(t *testing.T) {
	cfg := testConfig()
	stats := logging.NewTokenStats("")
	api := NewAPI(cfg, stats, "")

	req := httptest.NewRequest("PUT", "/api/task-type", strings.NewReader(`{"task_type":"nonexistent"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	api.HandleSetTaskType(w, req)

	if w.Code != 400 {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestHealthCheck(t *testing.T) {
	cfg := testConfig()
	stats := logging.NewTokenStats("")
	api := NewAPI(cfg, stats, "")

	req := httptest.NewRequest("GET", "/api/health", nil)
	w := httptest.NewRecorder()
	api.HandleHealth(w, req)

	if w.Code != 200 {
		t.Errorf("expected 200, got %d", w.Code)
	}
}
```

**Step 2: Run test to verify it fails**

```bash
go test ./internal/control/ -v
```

Expected: FAIL

**Step 3: Write implementation**

Create `internal/control/api.go`:
```go
package control

import (
	"encoding/json"
	"net/http"

	"github.com/roach/claude-router/internal/config"
	"github.com/roach/claude-router/internal/logging"
)

type API struct {
	cfg        *config.Config
	stats      *logging.TokenStats
	configPath string
}

func NewAPI(cfg *config.Config, stats *logging.TokenStats, configPath string) *API {
	return &API{cfg: cfg, stats: stats, configPath: configPath}
}

func (a *API) HandleStatus(w http.ResponseWriter, r *http.Request) {
	status := map[string]interface{}{
		"current_task": a.cfg.GetCurrentTask(),
		"stats":        a.stats.Summary(),
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}

func (a *API) HandleSetTaskType(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TaskType string `json:"task_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request body"}`, http.StatusBadRequest)
		return
	}

	if err := a.cfg.SetCurrentTask(req.TaskType); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok", "current_task": req.TaskType})
}

func (a *API) HandleReload(w http.ResponseWriter, r *http.Request) {
	if a.configPath == "" {
		http.Error(w, `{"error":"no config path"}`, http.StatusInternalServerError)
		return
	}
	newCfg, err := config.Load(a.configPath)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	// Preserve current task from old config if not set
	*a.cfg = *newCfg
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "reloaded"})
}

func (a *API) HandleStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(a.stats.Summary())
}

func (a *API) HandleStatsReset(w http.ResponseWriter, r *http.Request) {
	a.stats.Reset()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "reset"})
}

func (a *API) HandleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"ok"}`))
}

func (a *API) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/status", a.HandleStatus)
	mux.HandleFunc("PUT /api/task-type", a.HandleSetTaskType)
	mux.HandleFunc("POST /api/reload", a.HandleReload)
	mux.HandleFunc("GET /api/stats", a.HandleStats)
	mux.HandleFunc("POST /api/stats/reset", a.HandleStatsReset)
	mux.HandleFunc("GET /api/health", a.HandleHealth)
}
```

**Step 4: Run tests**

```bash
go test ./internal/control/ -v
```

Expected: ALL PASS

**Step 5: Commit**

```bash
git add internal/control/
git commit -m "feat: add control API for task-type switching and stats"
```

---

### Task 11: Router Server Entrypoint

**Files:**
- Modify: `cmd/router/main.go`

**Step 1: Write the server main**

Update `cmd/router/main.go`:
```go
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/fsnotify/fsnotify"
	"github.com/roach/claude-router/internal/config"
	"github.com/roach/claude-router/internal/control"
	"github.com/roach/claude-router/internal/logging"
	"github.com/roach/claude-router/internal/proxy"
)

func main() {
	configPath := flag.String("config", "config.yaml", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	// Ensure log directory exists
	os.MkdirAll("logs", 0755)

	stats := logging.NewTokenStats(cfg.Logging.TokenStatsFile)
	stats.Load()

	// Set up HTTP mux
	mux := http.NewServeMux()

	// Proxy handler for /v1/messages
	proxyHandler := proxy.NewHandler(cfg)
	mux.Handle("POST /v1/messages", proxyHandler)

	// Control API
	api := control.NewAPI(cfg, stats, *configPath)
	api.RegisterRoutes(mux)

	// Config file watcher
	go watchConfig(*configPath, cfg)

	// Periodic stats save
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		stats.Save()
		os.Exit(0)
	}()

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	log.Printf("claude-router listening on %s (task: %s)", addr, cfg.GetCurrentTask())
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func watchConfig(path string, cfg *config.Config) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Printf("config watcher disabled: %v", err)
		return
	}
	defer watcher.Close()

	watcher.Add(path)
	for {
		select {
		case event := <-watcher.Events:
			if event.Op&fsnotify.Write == fsnotify.Write {
				newCfg, err := config.Load(path)
				if err != nil {
					log.Printf("config reload failed: %v", err)
					continue
				}
				*cfg = *newCfg
				log.Printf("config reloaded (task: %s)", cfg.GetCurrentTask())
			}
		case err := <-watcher.Errors:
			log.Printf("config watcher error: %v", err)
		}
	}
}
```

**Step 2: Verify build**

```bash
make build
```

Expected: Builds successfully

**Step 3: Commit**

```bash
git add cmd/router/main.go
git commit -m "feat: add router server entrypoint with config watching"
```

---

### Task 12: CR CLI Tool

**Files:**
- Modify: `cmd/cr/main.go`

**Step 1: Write the CLI**

Update `cmd/cr/main.go`:
```go
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
)

const defaultAddr = "http://127.0.0.1:8080"

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	addr := os.Getenv("CR_ADDR")
	if addr == "" {
		addr = defaultAddr
	}

	switch os.Args[1] {
	case "set":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "usage: cr set <task-type>")
			os.Exit(1)
		}
		setTaskType(addr, os.Args[2])
	case "status":
		getStatus(addr)
	case "list":
		getStatus(addr) // status includes task info
	case "reload":
		doPost(addr, "/api/reload")
	case "stats":
		if len(os.Args) >= 3 && os.Args[2] == "reset" {
			doPost(addr, "/api/stats/reset")
		} else {
			getJSON(addr, "/api/stats")
		}
	default:
		printUsage()
		os.Exit(1)
	}
}

func setTaskType(addr, taskType string) {
	body, _ := json.Marshal(map[string]string{"task_type": taskType})
	resp, err := http.NewRequest("PUT", addr+"/api/task-type", bytes.NewReader(body))
	if err != nil {
		fatal(err)
	}
	resp.Header.Set("Content-Type", "application/json")
	client := &http.Client{}
	r, err := client.Do(resp)
	if err != nil {
		fatal(err)
	}
	defer r.Body.Close()
	printResponse(r)
}

func getStatus(addr string) {
	getJSON(addr, "/api/status")
}

func getJSON(addr, path string) {
	resp, err := http.Get(addr + path)
	if err != nil {
		fatal(err)
	}
	defer resp.Body.Close()
	printResponse(resp)
}

func doPost(addr, path string) {
	resp, err := http.Post(addr+path, "application/json", nil)
	if err != nil {
		fatal(err)
	}
	defer resp.Body.Close()
	printResponse(resp)
}

func printResponse(resp *http.Response) {
	data, _ := io.ReadAll(resp.Body)
	var pretty bytes.Buffer
	if json.Indent(&pretty, data, "", "  ") == nil {
		fmt.Println(pretty.String())
	} else {
		fmt.Println(string(data))
	}
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}

func printUsage() {
	fmt.Println(`cr - claude-router CLI

Usage:
  cr set <task-type>   Switch current task type
  cr status            Show current status and stats
  cr list              List task types
  cr reload            Force config reload
  cr stats             Show token usage stats
  cr stats reset       Reset token counters

Environment:
  CR_ADDR              Router address (default: http://127.0.0.1:8080)`)
}
```

**Step 2: Verify build**

```bash
make build
```

Expected: Both binaries build

**Step 3: Commit**

```bash
git add cmd/cr/main.go
git commit -m "feat: add cr CLI tool for router control"
```

---

### Task 13: Example Config & Integration Test

**Files:**
- Create: `config.example.yaml`
- Update `internal/proxy/handler.go` to integrate token stats

**Step 1: Create example config**

Create `config.example.yaml`:
```yaml
server:
  port: 8080
  host: "127.0.0.1"

current_task: default

providers:
  claude:
    base_url: ""
    auth_token: ""        # Leave empty to use ANTHROPIC_API_KEY env var
    auth_token_env: "ANTHROPIC_API_KEY"
    timeout_ms: 120000
  glm:
    base_url: "https://api.z.ai/api/anthropic"
    auth_token: ""        # Set your token here or use env var
    auth_token_env: "GT_GLM_AUTH_TOKEN"
    timeout_ms: 300000
    headers:
      anthropic-version: "2023-06-01"
  kimi:
    base_url: "https://api.kimi.com/coding/"
    auth_token: ""        # Set your token here or use env var
    auth_token_env: "GT_KIMI_AUTH_TOKEN"
    timeout_ms: 120000

tier_patterns:
  haiku: ["haiku", "glm-4.7-flash"]
  sonnet: ["sonnet", "glm-5", "kimi-k2.5"]
  opus: ["opus"]

task_types:
  research:
    haiku:
      - provider: glm
        weight: 80
        model: "glm-4.7-flash"
      - provider: kimi
        weight: 20
        model: "kimi-k2.5"
    sonnet:
      - provider: kimi
        weight: 60
        model: "kimi-k2.5"
      - provider: glm
        weight: 30
        model: "glm-5"
      - provider: claude
        weight: 10
    opus:
      - provider: claude
        weight: 80
      - provider: glm
        weight: 20
        model: "glm-5"

  coding:
    haiku:
      - provider: glm
        weight: 100
        model: "glm-4.7-flash"
    sonnet:
      - provider: claude
        weight: 60
      - provider: glm
        weight: 40
        model: "glm-5"
    opus:
      - provider: claude
        weight: 100

  default:
    haiku:
      - provider: glm
        weight: 100
        model: "glm-4.7-flash"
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
```

**Step 2: Run full test suite**

```bash
make test
```

Expected: ALL PASS

**Step 3: Commit**

```bash
git add config.example.yaml Makefile .gitignore
git commit -m "feat: add example config, Makefile, and gitignore"
```

---

### Task 14: Integration with Token Stats in Handler

**Files:**
- Modify: `internal/proxy/handler.go` — add TokenStats field
- Modify: `cmd/router/main.go` — wire stats into handler

**Step 1: Update handler to accept and use TokenStats**

Add `Stats *logging.TokenStats` field to `Handler` struct, call `stats.Record()` after successful response. Update `NewHandler` signature to `NewHandler(cfg *config.Config, stats *logging.TokenStats)`.

Update proxy handler construction in `cmd/router/main.go`:
```go
proxyHandler := proxy.NewHandler(cfg, stats)
```

**Step 2: Run full test suite**

```bash
make test
```

Expected: ALL PASS (update tests to pass nil stats where needed)

**Step 3: Commit**

```bash
git add internal/proxy/handler.go internal/proxy/handler_test.go cmd/router/main.go
git commit -m "feat: wire token stats into proxy handler"
```

---

### Task 15: Final Smoke Test

**Step 1: Copy example config**

```bash
cp config.example.yaml config.yaml
```

**Step 2: Start router**

```bash
make run
```

Expected: `claude-router listening on 127.0.0.1:8080 (task: default)`

**Step 3: Test health endpoint**

```bash
curl http://127.0.0.1:8080/api/health
```

Expected: `{"status":"ok"}`

**Step 4: Test CLI**

```bash
./bin/cr status
./bin/cr set research
./bin/cr status
```

Expected: Task type changes to "research"

**Step 5: Test with Claude Code (manual)**

```bash
export ANTHROPIC_BASE_URL=http://127.0.0.1:8080
claude
```

Verify requests are routed according to config weights.

**Step 6: Final commit**

```bash
git add -A
git commit -m "chore: complete claude-router v1 implementation"
```
