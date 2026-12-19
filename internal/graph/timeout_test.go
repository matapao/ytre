package graph

import (
	"math"
	"testing"
	"time"
)

func TestTimeout(t *testing.T) {
	for asked, want := range map[int]time.Duration{
		0: time.Minute, -5: time.Minute, 1: time.Second, 120: 2 * time.Minute,
		86400: maxTimeout, 86401: maxTimeout, math.MaxInt: maxTimeout,
	} {
		if got := timeoutOf(&Client{TimeoutSec: asked}); got != want {
			t.Errorf("timeout_sec %d gives %v, not %v", asked, got, want)
		}
	}
}
