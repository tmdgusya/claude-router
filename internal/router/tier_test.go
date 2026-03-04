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
