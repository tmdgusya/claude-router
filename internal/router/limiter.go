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
