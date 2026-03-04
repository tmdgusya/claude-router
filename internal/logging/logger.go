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
