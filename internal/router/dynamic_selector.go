package router

import (
	"math"
	"math/rand"
	"sync"

	"github.com/roach/claude-router/internal/config"
	"github.com/roach/claude-router/internal/storage"
)

var taskDifficulties = map[string]float64{
	"planning":  0.9,
	"coding":    0.8,
	"research":  0.7,
	"default":   0.5,
	"quick_fix": 0.3,
}

type DynamicSelector struct {
	store storage.Store
	mu    sync.RWMutex
	
	// Weights for intelligence vs stability
	wInt float64
	wStb float64
	tau  float64 // Temperature for softmax
}

func NewDynamicSelector(store storage.Store) *DynamicSelector {
	return &DynamicSelector{
		store: store,
		wInt:  0.7,
		wStb:  0.3,
		tau:   0.1,
	}
}

func (s *DynamicSelector) Select(routes []config.RouteEntry, taskType string, exclude map[string]bool) *config.RouteEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if len(routes) == 0 {
		return nil
	}

	if s.store == nil {
		// Fallback to simple weighted random if no store
		return NewWeightedSelector().SelectExcluding(routes, exclude)
	}

	metrics, err := s.store.GetMetrics()
	if err != nil {
		// Fallback to simple weighted random if metrics unavailable
		return NewWeightedSelector().SelectExcluding(routes, exclude)
	}

	difficulty := taskDifficulties[taskType]
	if difficulty == 0 {
		difficulty = taskDifficulties["default"]
	}

	var utilities []float64
	var filteredRoutes []config.RouteEntry

	for _, r := range routes {
		if exclude != nil && exclude[r.Provider] {
			continue
		}

		m, ok := metrics[r.Provider]
		if !ok {
			// Initial metrics for new providers
			m = storage.DefaultProviderMetrics()
		}

		// U_ij = w1 * (I_j * D_i) + w2 * (SR_j * S_j)
		u := s.wInt*(m.Intelligence*difficulty) + s.wStb*(m.SuccessRate*m.Stability)
		utilities = append(utilities, u)
		filteredRoutes = append(filteredRoutes, r)
	}

	if len(filteredRoutes) == 0 {
		return nil
	}

	// Softmax selection
	return s.softmaxSelect(filteredRoutes, utilities)
}

func (s *DynamicSelector) softmaxSelect(routes []config.RouteEntry, utilities []float64) *config.RouteEntry {
	if len(routes) == 1 {
		return &routes[0]
	}

	probs := make([]float64, len(utilities))
	var sumExp float64

	// Subtract max for numerical stability (prevents overflow in math.Exp)
	maxU := utilities[0]
	for _, u := range utilities {
		if u > maxU {
			maxU = u
		}
	}

	for i, u := range utilities {
		exp := math.Exp((u - maxU) / s.tau)
		probs[i] = exp
		sumExp += exp
	}

	pick := rand.Float64() * sumExp
	var cumulative float64
	for i, p := range probs {
		cumulative += p
		if pick <= cumulative {
			return &routes[i]
		}
	}

	return &routes[0]
}
