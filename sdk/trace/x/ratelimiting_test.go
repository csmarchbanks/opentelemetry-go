// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package x

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"go.opentelemetry.io/otel/trace"
)

// fakeClock is a monotonically-advancing clock injected into the sampler.
type fakeClock struct {
	now atomic.Int64 // ns
}

func (c *fakeClock) advance(d time.Duration) {
	c.now.Add(int64(d))
}

func (c *fakeClock) Now() time.Time {
	return time.Unix(0, c.now.Load())
}

func TestConsistentRateLimiting_BelowBudgetIsPassThrough(t *testing.T) {
	clk := &fakeClock{}
	clk.now.Store(int64(1 * time.Second))
	c := ConsistentRateLimiting(ConsistentAlwaysOn(), 100, WithRateLimitingClock(clk.Now))

	// Simulate 1 call/s for 10 seconds — well below the 100/s budget.
	for i := range 10 {
		intent := c.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
		assert.True(t, intent.ThresholdValid)
		assert.Equal(t, uint64(0), intent.Threshold, "iter=%d", i)
		clk.advance(time.Second)
	}
}

func TestConsistentRateLimiting_RatchetsAboveBudget(t *testing.T) {
	clk := &fakeClock{}
	clk.now.Store(int64(1 * time.Second))
	// 1 span/sec budget.
	c := ConsistentRateLimiting(
		ConsistentAlwaysOn(), 1,
		WithRateLimitingClock(clk.Now),
		WithRateLimitingAdaptation(time.Second),
	)

	// Burn in: hit 1000 spans/sec for 2 seconds (well above 1/s budget).
	var lastThreshold uint64
	for range 2000 {
		intent := c.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
		lastThreshold = intent.Threshold
		clk.advance(time.Millisecond) // 1000/s
	}
	// After warmup, threshold should be substantially > 0.
	assert.Greater(
		t,
		lastThreshold,
		uint64(0x80000000000000),
		"threshold should be above the 0.5 mark when rate is 1000x budget",
	)
}

func TestConsistentRateLimiting_PreservesUnreliableDrop(t *testing.T) {
	c := ConsistentRateLimiting(ConsistentAlwaysOff(), 10)
	intent := c.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
	assert.False(t, intent.ThresholdValid)
}

func TestConsistentRateLimiting_TargetZeroDrops(t *testing.T) {
	c := ConsistentRateLimiting(ConsistentAlwaysOn(), 0)
	intent := c.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
	assert.False(t, intent.ThresholdValid)
}

func TestConsistentRateLimiting_ConcurrentRace(t *testing.T) {
	clk := &fakeClock{}
	clk.now.Store(int64(1 * time.Second))
	c := ConsistentRateLimiting(ConsistentAlwaysOn(), 100, WithRateLimitingClock(clk.Now))
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 1000 {
				_ = c.GetSamplingIntent(t.Context(), "", trace.SpanKindUnspecified, nil, nil)
			}
		})
	}
	wg.Wait()
}

func TestConsistentRateLimiting_Description(t *testing.T) {
	c := ConsistentRateLimiting(ConsistentAlwaysOn(), 5.5)
	assert.Equal(t, "ConsistentRateLimiting{target=5.5/s,delegate=ConsistentAlwaysOn}", c.Description())
}
