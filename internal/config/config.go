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
	BaseURL       string            `yaml:"base_url"`
	AuthToken     string            `yaml:"auth_token"`
	AuthTokenEnv  string            `yaml:"auth_token_env"`
	TimeoutMs     int               `yaml:"timeout_ms"`
	MaxConcurrent int               `yaml:"max_concurrent"` // 0 = unlimited
	Headers       map[string]string `yaml:"headers"`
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
	Level        string `yaml:"level"`
	File         string `yaml:"file"`
	TokenStatsDB string `yaml:"token_stats_db"`
}

type Config struct {
	mu           sync.RWMutex
	Server       ServerConfig                       `yaml:"server"`
	CurrentTask  string                             `yaml:"current_task"`
	Providers    map[string]ProviderConfig          `yaml:"providers"`
	TierPatterns map[string][]string                `yaml:"tier_patterns"`
	TaskTypes    map[string]map[string][]RouteEntry `yaml:"task_types"`
	Fallback     FallbackConfig                     `yaml:"fallback"`
	Logging      LoggingConfig                      `yaml:"logging"`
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

// UpdateFrom safely copies fields from another Config under the mutex.
func (c *Config) UpdateFrom(other *Config) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Server = other.Server
	c.Providers = other.Providers
	c.TierPatterns = other.TierPatterns
	c.TaskTypes = other.TaskTypes
	c.Fallback = other.Fallback
	c.Logging = other.Logging
	// Preserve CurrentTask if the new config doesn't set one
	if other.CurrentTask != "" {
		c.CurrentTask = other.CurrentTask
	}
}

func (c *Config) GetProvider(name string) (ProviderConfig, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	p, ok := c.Providers[name]
	return p, ok
}
