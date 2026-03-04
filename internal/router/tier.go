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
