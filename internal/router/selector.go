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
