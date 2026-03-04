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
