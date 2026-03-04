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
